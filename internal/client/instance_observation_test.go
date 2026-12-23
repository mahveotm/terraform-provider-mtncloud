package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAgentEvidence(t *testing.T) {
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/instances/1":
			fmt.Fprint(w, `{"instance":{"id":1,"status":"running","containerDetails":[{"server":{"agentInstalled":"on","agentVersion":"2.3.4","lastAgentUpdate":"2026-01-02T03:04:05+01:00"}}]}}`)
		case "/api/containers/6":
			fmt.Fprint(w, `{"container":{"id":6,"instance":{"id":2},"server":{"id":7,"agentInstalled":true}}}`)
		case "/api/containers/8":
			fmt.Fprint(w, `{"container":{"id":8,"instance":{"id":2},"server":{"id":9}}}`)
		case "/api/servers/9":
			fmt.Fprint(w, `{"server":{"id":9,"agentInstalled":false,"agentVersion":"2.3.4"}}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	defer closeServer()
	vm, err := c.GetInstance(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	obs, err := c.ObserveAgent(t.Context(), vm, true)
	if err != nil || obs.Status != "installed" || obs.Source != "instance" || obs.Version != "2.3.4" || obs.LastUpdate != "2026-01-02T02:04:05Z" {
		t.Fatalf("%+v %v", obs, err)
	}
	vm = &Instance{ID: 2, Status: "running"}
	if obs, err = c.ObserveAgent(t.Context(), vm, true); err != nil || obs.Status != "unverified" {
		t.Fatalf("running is not proof: %+v %v", obs, err)
	}
	vm.Containers = []int64{6}
	if obs, err = c.ObserveAgent(t.Context(), vm, true); err != nil || obs.Source != "container" || obs.Status != "installed" {
		t.Fatalf("%+v %v", obs, err)
	}
	vm.Containers = []int64{8}
	if obs, err = c.ObserveAgent(t.Context(), vm, true); err != nil || obs.Status != "not_installed" || obs.Source != "server" {
		t.Fatalf("%+v %v", obs, err)
	}
}

func TestInstanceFailureHistory(t *testing.T) {
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/processes":
			if r.URL.Query().Get("instanceId") != "7" {
				t.Error("missing instance filter")
			}
			fmt.Fprint(w, `{"processes":[{"id":2,"instanceId":7,"status":"failed","dateCreated":"2026-01-02T00:00:00Z"},{"id":99,"instanceId":8,"status":"failed","error":"unrelated"},{"id":3,"instanceId":7,"status":"failed","dateCreated":"2025-12-31T00:00:00Z","error":"old failure"}]}`)
		case "/api/processes/2":
			fmt.Fprint(w, `{"process":{"id":2,"instanceId":7,"events":[{"status":"complete","message":"unrelated"},{"status":"error","processType":{"name":"Allocate IP"},"message":"no free address","error":"password=secret","output":"private output"}]}}`)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	})
	defer closeServer()
	msg := c.InstanceFailure(t.Context(), &Instance{ID: 7, Status: "failed", StatusMsg: "Bearer secret"})
	if !strings.Contains(msg, "Allocate IP") || !strings.Contains(msg, "no free address") || strings.Contains(msg, "secret") || strings.Contains(msg, "unrelated") || strings.Contains(msg, "private output") || strings.Contains(msg, "old failure") {
		t.Fatal(msg)
	}
}

func TestOptionalHistoryDoesNotMaskDenial(t *testing.T) {
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/servers/9" {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `<h1>Access Restricted</h1>Reference ID: waf-1234`)
			return
		}
		if r.URL.Path == "/api/instances/7/history" {
			fmt.Fprint(w, `{"processes":[{"status":"error","statusMessage":"disk unavailable"}]}`)
			return
		}
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"msg":"Unauthorized"}`)
	})
	defer closeServer()
	if msg := c.InstanceFailure(t.Context(), &Instance{ID: 7, Status: "error"}); !strings.Contains(msg, "disk unavailable") {
		t.Fatal(msg)
	}
	vm := &Instance{ID: 7, Status: "running", server: agentServer{ID: 9}}
	if obs, err := c.ObserveAgent(t.Context(), vm, true); err == nil || !strings.Contains(err.Error(), "waf-1234") || obs.Status != "unverified" {
		t.Fatalf("firewall block: %+v %v", obs, err)
	}
	if _, err := c.GetInstance(t.Context(), 7); err == nil || IsNotFound(err) {
		t.Fatalf("required read: %v", err)
	}
}

func TestInstanceProvisionTimeout(t *testing.T) {
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/instances/7/history" {
			fmt.Fprint(w, `{"processes":[{"id":44,"instanceId":7,"status":"Waiting for Agent Connectivity from Server","message":"secret","output":"secret"}]}`)
			return
		}
		fmt.Fprint(w, `{"instance":{"id":7,"status":"provisioning","config":{"noAgent":false}}}`)
	})
	defer closeServer()
	ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer cancel()
	_, err := c.WaitForInstanceStatus(ctx, 7, "running", time.Minute)
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "provisioning") || !strings.Contains(err.Error(), "agent registration") || !strings.Contains(err.Error(), "Process 44") || strings.Contains(err.Error(), "secret") {
		t.Fatal(err)
	}
}

func TestFloatingIPDetachRechecksAddressAfterRateLimit(t *testing.T) {
	var writes atomic.Int32
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/instances/7":
			fmt.Fprintf(w, `{"instance":{"id":7,"containers":[14],"externalIp":"192.0.2.%d"}}`, 1+writes.Load())
		case "PUT /api/containers/14/detach-floating-ip":
			if writes.Add(1) == 1 {
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			w.WriteHeader(http.StatusBadRequest)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	})
	defer closeServer()
	vm := &Instance{ID: 7, Containers: []int64{14}, ExternalIP: "192.0.2.1"}
	if _, err := c.SetFloatingIP(t.Context(), vm, vm.ExternalIP, ""); err == nil || !strings.Contains(err.Error(), "unexpected external IP") || writes.Load() != 1 {
		t.Fatalf("expected changed address to block retry, got %d writes and %v", writes.Load(), err)
	}
}
