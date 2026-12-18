package client

import (
	"io"
	"net/http"
	"testing"
)

func TestPowerScheduleWindow(t *testing.T) {
	if !validPowerWindow("06:30-18:15") || !validPowerWindow("00:00-00:00") || validPowerWindow("09:00-09:00") || validPowerWindow("18:00-06:00") {
		t.Fatal("unexpected schedule window validation")
	}
}

func TestPowerScheduleDetachRequiresMatchingAssignment(t *testing.T) {
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected write: %s", r.Method)
		}
		if r.URL.Path == "/api/instances/1" {
			_, _ = io.WriteString(w, `{"instance":{"id":1,"powerSchedule":{"type":{"id":8}}}}`)
			return
		}
		_, _ = io.WriteString(w, `{"instance":{"id":2}}`)
	})
	defer closeServer()
	for _, id := range []int64{1, 2} {
		if _, err := c.ChangeInstancePowerSchedule(t.Context(), id, 7, 0); err == nil {
			t.Fatalf("unsafe detach on instance %d", id)
		}
	}
}
