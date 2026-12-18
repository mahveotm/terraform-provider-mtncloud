package client

import (
	"net/http"
	"testing"
)

func TestSetInstancePowerResumesSuspendWait(t *testing.T) {
	c, closeFn := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/instances/42" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		_, _ = w.Write([]byte(`{"instance":{"id":42,"status":"suspended"}}`))
	})
	defer closeFn()

	vm, err := c.SetInstancePower(t.Context(), &Instance{ID: 42, Status: "suspending"}, "suspended")
	if err != nil || vm.Status != "suspended" {
		t.Fatalf("expected confirmed suspension, got %#v, %v", vm, err)
	}
}
