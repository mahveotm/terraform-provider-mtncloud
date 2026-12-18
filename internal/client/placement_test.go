package client

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPlacementReviewAndWriteGuard(t *testing.T) {
	// Both network IDs are approved, but the second NIC's network moved to another project.
	reads := map[string]string{
		"/api/whoami":            `{"user":{"id":9,"account":{"id":41}}}`,
		"/api/groups/1":          `{"group":{"id":1,"cloudIds":[2]}}`,
		"/api/options/zonePools": `{"data":[{"id":3,"value":"pool-3"},{"id":4,"value":"pool-4"}]}`,
		"/api/networks":          `{"meta":{"total":2},"networks":[{"id":10},{"id":11}]}`,
		"/api/networks/10":       `{"network":{"id":10,"zone":{"id":2},"site":{"id":1},"zonePool":{"id":3}}}`,
		"/api/networks/11":       `{"network":{"id":11,"zone":{"id":2},"site":{"id":1},"zonePool":{"id":4},"cidr":"10.1.0.0/24"}}`,
		"/api/instances":         `{"meta":{"total":1},"instances":[{"id":7}]}`,
		"/api/instances/7":       `{"instance":{"id":7,"powerSchedule":null,"site":{"id":1},"cloud":{"id":2},"config":{"resourcePoolId":"pool-3"},"interfaces":[{"network":{"id":10},"primaryInterface":true},{"network":{"id":11},"primaryInterface":false}]}}`,
		"/api/storage-buckets":   `{"meta":{"total":0},"storageBuckets":[]}`,
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := reads[r.URL.Path]
		if !ok || r.Method != http.MethodGet {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, body)
	}))
	defer srv.Close()

	file := filepath.Join(t.TempDir(), "policy.json")
	raw := []byte(`{"tenant_id":41,"console_origin":"` + srv.URL + `","expires_at":"2099-01-01T00:00:00Z",
		"placements":[{"group_id":1,"cloud_id":2,"project_id":3,"network_ids":[10,11],"owner":"security","evidence_ref":"doc","approval_id":"42"},
		{"group_id":1,"cloud_id":2,"project_id":4,"network_cidrs":["10.1.0.0/24"],"owner":"security","evidence_ref":"doc","approval_id":"43"}]}`)
	if err := os.WriteFile(file, raw, 0600); err != nil {
		t.Fatal(err)
	}
	p, err := LoadPlacementPolicy(file, fmt.Sprintf("%x", sha256.Sum256(raw)))
	if err != nil {
		t.Fatal(err)
	}
	c, err := New(Config{URL: srv.URL, Token: "test", PlacementPolicy: p})
	if err != nil {
		t.Fatal(err)
	}
	c.httpClient.Transport = srv.Client().Transport
	review, err := c.ReviewPlacements(t.Context(), []int64{3})
	if err != nil || !review.Complete || !slices.Equal(review.Exceptions, []string{"network:11:network_outside_policy", "instance:7:network_outside_placement"}) {
		t.Fatalf("unexpected placement review: %+v (%v)", review, err)
	}
	if _, err := c.InstancePowerSchedule(t.Context(), 7); err == nil {
		t.Fatal("accepted a null schedule on a VM outside the approved placement")
	}
	if err := c.DeleteInstance(t.Context(), 7); err == nil {
		t.Fatal("allowed deletion across projects")
	}
	if err := c.DeleteNetwork(t.Context(), 11); err == nil {
		t.Fatal("CIDR approval overrode an explicit network ID in another project")
	}
	if err := os.WriteFile(file, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteNetwork(t.Context(), 10); err == nil || !strings.Contains(err.Error(), "placement_policy_sha256") {
		t.Fatalf("expected digest mismatch on previously approved network: %v", err)
	}
}
