package client

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestBoostCacheRejectsNetworkFromAnotherProject(t *testing.T) {
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/groups":
			fmt.Fprint(w, `{"meta":{"total":1},"groups":[{"id":1,"name":"group","zones":[{"id":4}]}]}`)
		case "GET /api/options/zonePools":
			fmt.Fprint(w, `{"data":[{"id":6,"name":"project","value":"pool-6"}]}`)
		case "GET /api/networks/10":
			fmt.Fprint(w, `{"network":{"id":10,"site":{"id":1},"zone":{"id":4},"zonePool":{"id":7}}}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	})
	defer closeServer()
	_, err := c.BoostCacheOrder(t.Context(), BoostCacheInput{
		Group: "group", ResourcePool: "project", NetworkID: 10, Name: "cache", Plan: "G1S1",
		RootVolumeSize: 10, ValkeyVersion: "9.1.4", AdminUsername: "user", AdminPassword: "test",
	})
	if err == nil || !strings.Contains(err.Error(), "network 10 must belong") {
		t.Fatalf("expected project mismatch, got %v", err)
	}
}
