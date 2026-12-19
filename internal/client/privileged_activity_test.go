package client

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestActivityRemainingTotal(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/whoami" {
			fmt.Fprint(w, `{"user":{"id":9,"account":{"id":41}}}`)
			return
		}
		offset, err := strconv.Atoi(r.URL.Query().Get("offset"))
		if r.URL.Path != "/api/activity" || err != nil || offset < 0 || offset >= 3 {
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, `{"activity":[{"_id":"11111111-1111-1111-1111-11111111111%d","ts":"2026-01-01T00:00:0%d+0000","activityType":"Admin","user":{"id":9},"objectType":"User","objectId":5,"success":false}],"meta":{"offset":%d,"size":1,"max":1,"total":%d}}`, offset, offset, offset, 3-offset)
	}))
	defer s.Close()
	c, err := New(Config{URL: s.URL, Token: "test"})
	if err != nil {
		t.Fatal(err)
	}
	c.httpClient.Transport = s.Client().Transport
	report, err := c.ReviewActivity(t.Context(), 41, "2026-01-01T00:00:00Z", "2026-01-01T00:00:02Z")
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Events) != 3 || len(report.Unresolved) != 0 {
		t.Fatalf("expected all three events, got %d, unresolved %v", len(report.Events), report.Unresolved)
	}
}
