package client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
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
	if e != nil || k.matchesTopology(1, 1) {
		t.Fatal("duplicate node accepted")
	}
	c.apiURL = "http://example.invalid/api"
	if c.verifiedHTTPS() {
		t.Fatal("plaintext connection accepted")
	}
}
