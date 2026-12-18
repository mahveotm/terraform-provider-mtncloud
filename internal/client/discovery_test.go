package client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInventoryRejectsRepeatedPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		offset := r.URL.Query().Get("offset")
		if offset != "0" && offset != "1" {
			t.Errorf("unexpected offset %q", offset)
		}
		fmt.Fprint(w, `{"instances":[{"id":42,"name":"web"}],"meta":{"total":2}}`)
	}))
	defer server.Close()
	c, err := New(Config{URL: server.URL, Token: "test-token"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.ListInstances(context.Background()); err == nil || !strings.Contains(err.Error(), "repeated") {
		t.Fatalf("expected a repeated page error, got %v", err)
	}
}
