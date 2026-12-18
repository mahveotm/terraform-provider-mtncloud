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

func TestProjectSecurityGroupsUsesMatchingLocationAcrossPages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("offset") {
		case "0":
			fmt.Fprint(w, `{"securityGroups":[{"id":1,"name":"default","locations":[{"zone":{"id":4},"zonePool":{"id":207}}]}],"meta":{"total":2}}`)
		case "1":
			fmt.Fprint(w, `{"securityGroups":[{"id":2,"name":"default","locations":[{"zone":{"id":4},"zonePool":{"id":208},"externalId":"verified"}]}],"meta":{"total":2}}`)
		default:
			t.Error("unexpected page")
		}
	}))
	defer server.Close()
	c, err := New(Config{URL: server.URL, Token: "test-token"})
	if err != nil {
		t.Fatal(err)
	}
	groups, err := c.References(context.Background(), "security_groups", ReferenceScope{CloudID: 4, PoolID: 208})
	if err != nil || len(groups) != 1 || groups[0].ID != "2" || groups[0].ExternalID != "verified" {
		t.Fatalf("groups = %+v, error = %v", groups, err)
	}
}
