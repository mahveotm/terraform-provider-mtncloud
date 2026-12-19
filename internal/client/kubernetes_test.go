package client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestKubernetesAccessAndTopology(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/clusters/7/api-config" {
			fmt.Fprint(w, `{"serviceAccess":"test-only"}`)
			return
		}
		fmt.Fprint(w, `{"cluster":{"id":7,"name":"test","uuid":"pinned","type":{"code":"kubernetes-cluster"},"servers":[{"id":1,"computeServerType":{"nodeType":"kube-master"}},{"id":1,"computeServerType":{"nodeType":"kube-worker"}}]}}`)
	}))
	defer s.Close()
	c, err := New(Config{URL: s.URL, Token: "fake"})
	if err != nil {
		t.Fatal(err)
	}
	c.httpClient = s.Client()
	ctx := context.Background()
	if value, e := c.ClusterConfig(ctx, 7, "pinned"); e != nil || value != "test-only" {
		t.Fatal("verified access failed")
	}
	k, e := c.Cluster(ctx, 7)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, _, ok := k.topology(); ok {
		t.Fatal("duplicate node accepted")
	}
	c.apiURL = "http://example.invalid/api"
	if c.verifiedHTTPS() {
		t.Fatal("plaintext connection accepted")
	}
}

func TestKubernetesBindingSurvivesDrift(t *testing.T) {
	var denied atomic.Bool
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/catalog/items/8":
			fmt.Fprint(w, `{"item":{"id":8,"type":{"id":9},"execution":{"id":10,"status":"success"}}}`)
		case "/api/job-executions/10":
			fmt.Fprint(w, `{"jobExecution":{"id":10,"status":"success","process":{"status":"complete","clusterId":7}}}`)
		case "/api/clusters/7":
			fmt.Fprint(w, `{"cluster":{"id":7,"uuid":"original","name":"demo","status":"ok","site":{"id":1},"zone":{"id":2},"type":{"code":"kubernetes-cluster"},"servers":[{"id":5,"computeServerType":{"nodeType":"kube-master"}}]}}`)
		case "/api/groups":
			fmt.Fprint(w, `{"meta":{"total":1},"groups":[{"id":1,"name":"site","zones":[{"id":2}]}]}`)
		case "/api/options/zonePools":
			fmt.Fprint(w, `{"data":[{"id":3,"name":"project","value":"pool-3"}]}`)
		case "/api/networks/4":
			fmt.Fprint(w, `{"network":{"id":4,"zone":{"id":2},"site":{"id":1},"zonePool":{"id":3}}}`)
		case "/api/servers/5":
			if denied.Load() {
				w.WriteHeader(403)
				return
			}
			fmt.Fprint(w, `{"server":{"id":5,"zoneId":2,"siteId":1,"resourcePoolId":3,"interfaces":[{"network":{"id":4}}]}}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	defer closeServer()
	want := KubernetesExpectation{ProductID: 9, NetworkID: 4, Name: "demo", Masters: 1, CatalogScope: CatalogScope{Group: "site", ResourcePool: "pool-3"}}
	item, got, err := c.WaitForKubernetes(t.Context(), 8, want)
	if err != nil || got.Status != "running" || got.UUID != "original" || got.ExecutionID != 10 || got.Roles["5"] != "kube-master" {
		t.Fatalf("delivery %+v: %v", got, err)
	}
	want.KubernetesBinding = got.KubernetesBinding
	denied.Store(true)
	if got, e := c.VerifyKubernetes(t.Context(), want, item); e == nil || got.Status != "unverified" || got.Roles["5"] != "kube-master" {
		t.Fatalf("restricted read lost evidence: %+v", got)
	}
	denied.Store(false)
	want.Roles = map[string]string{"6": "kube-master"}
	if got, e := c.VerifyKubernetes(t.Context(), want, item); e == nil || got.Status != "drifted" || got.Roles["6"] != "kube-master" {
		t.Fatalf("adopted replacement: %+v", got)
	}
	want.UUID = "pinned"
	if got, e := c.VerifyKubernetes(t.Context(), want, item); e == nil || got.UUID != "pinned" || got.Status != "unverified" {
		t.Fatalf("changed UUID: %+v", got)
	}
}

func TestClusterChangeRequiresReadback(t *testing.T) {
	var posts atomic.Int32
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/clusters/7":
			enabled := posts.Load() == 2
			version := "v1"
			if posts.Load() == 4 {
				version = "v2"
			}
			fmt.Fprintf(w, `{"cluster":{"id":7,"name":"demo","uuid":"pinned","managed":true,"status":"ok","serviceVersion":%q,"type":{"code":"kubernetes-cluster"},"autoScalerEnabled":%t,"autoScalerGroups":[{"id":9,"name":"workers","minNodes":2,"maxNodes":4}]}}`, version, enabled)
		case "GET /api/clusters/7/available-updates":
			fmt.Fprint(w, `{"updateDefinitions":[{"id":8,"updateVersion":"v2"}],"meta":{"total":1}}`)
		case "POST /api/clusters/7/execute-update":
			posts.Add(1)
			fmt.Fprint(w, `{"success":true}`)
		case "POST /api/clusters/7/configure-autoscaler":
			if posts.Add(1) == 1 {
				w.WriteHeader(429)
				return
			}
			fmt.Fprint(w, `{"success":true}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	defer closeServer()
	change := ClusterChange{ID: 7, UUID: "pinned", Current: "v1", Group: "workers", Min: 2, Max: 4}
	if err := c.ChangeCluster(t.Context(), change); err == nil || posts.Load() != 1 {
		t.Fatal("replayed a throttled change")
	}
	for range 2 {
		if err := c.ChangeCluster(t.Context(), change); err != nil {
			t.Fatal(err)
		}
	}
	if posts.Load() != 2 {
		t.Fatal("repeated a converged change")
	}
	k, err := c.Cluster(t.Context(), 7)
	if err != nil || !k.workerScaling(map[string]string{"1": "kube-master", "2": "kube-worker"}, map[string]string{"1": "kube-master", "2": "kube-worker", "3": "kube-worker"}, 2) {
		t.Fatal("worker expansion within bounds not recognized")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	change.Max = 6
	if err := c.ChangeCluster(ctx, change); err == nil || posts.Load() != 3 {
		t.Fatal("acknowledgement treated as completion")
	}
	upgrade := ClusterChange{ID: 7, UUID: "pinned", Current: "v1", Target: "v2", UpdateID: 8}
	for range 2 {
		if err := c.ChangeCluster(t.Context(), upgrade); err != nil {
			t.Fatal(err)
		}
	}
	if posts.Load() != 4 {
		t.Fatal("repeated upgrade")
	}
}
