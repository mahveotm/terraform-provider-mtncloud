package client

import (
	"fmt"
	"net/http"
	"testing"
)

func TestSnapshotChangesBlockPendingRestore(t *testing.T) {
	c, stop := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/backups/restores" || r.Method != "GET" {
			t.Errorf("unexpected operation %s %s", r.Method, r.URL.Path)
		}
		fmt.Fprint(w, `{"restores":[{"id":1,"instance":{"id":5},"status":"RUNNING"}],"meta":{"total":1}}`)
	})
	defer stop()
	if _, err := c.CreateSnapshot(t.Context(), 5, "test", "marker"); err == nil {
		t.Fatal("allowed creation during recovery")
	}
	if err := c.DeleteSnapshot(t.Context(), 5, InstanceSnapshot{ID: 8}); err == nil {
		t.Fatal("allowed deletion during recovery")
	}
}
