package client

import (
	"fmt"
	"net/http"
	"sync/atomic"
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

func TestBackupJobDeleteRechecksAssignmentsAfterRateLimit(t *testing.T) {
	var deletes atomic.Int32
	c, stop := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			if deletes.Add(1) == 1 {
				w.WriteHeader(http.StatusTooManyRequests)
			} else {
				w.WriteHeader(http.StatusBadRequest)
			}
			return
		}
		backups := "[]"
		if deletes.Load() > 0 {
			backups = `[{"id":10}]`
		}
		fmt.Fprintf(w, `{"job":{"id":7,"name":"test","code":"test","retentionCount":2,"backups":%s}}`, backups)
	})
	defer stop()
	if err := c.RemoveBackupJob(t.Context(), 7, "test"); err == nil || deletes.Load() != 1 {
		t.Fatalf("expected assignment to block retry, got %d deletes and %v", deletes.Load(), err)
	}
}
