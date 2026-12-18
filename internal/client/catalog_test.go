package client

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestCatalogCustomerView(t *testing.T) {
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/catalog-item-types":
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"success":false,"msg":"Unauthorized"}`)
		case "/api/catalog/types":
			fmt.Fprint(w, `{"catalogItemTypes":[{"id":1,"name":"Shared"},{"id":2,"name":"Shared"}]}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	defer closeServer()
	if _, err := c.CatalogItemBy(t.Context(), 0, "", "Shared"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("duplicate name: %v", err)
	}
	if item, err := c.CatalogItemBy(t.Context(), 2, "", ""); err != nil || item.Code != "" || item.Enabled != nil {
		t.Fatalf("customer-only metadata: %+v %v", item, err)
	}
}
