package client

import (
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCatalogCustomerView(t *testing.T) {
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/catalog-item-types":
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"success":false,"msg":"Unauthorized"}`)
		case "/api/catalog/types":
			fmt.Fprint(w, `{"catalogItemTypes":[{"id":1,"name":"Shared"},{"id":2,"name":"Shared"},
 {"id":3,"name":"MTN SQL Database · PostgreSQL"},{"id":4,"name":"MTN MySQL"},{"id":5,"name":"MTN MySQL Server"}]}`)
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
	if product, err := c.CatalogOrderProduct(t.Context(), "PoSQLINST01"); err != nil || product.ID != 3 || product.Code != "" {
		t.Fatalf("former name import: %+v %v", product, err)
	}
	if _, err := c.CatalogOrderProduct(t.Context(), "MySQLINST01"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("conflicting former and current names: %v", err)
	}
	if err := c.ValidateCatalogOrder(t.Context(), CatalogOrderRequest{Code: "PoSQLINST01"}); err == nil || !strings.Contains(err.Error(), "codes are unavailable") {
		t.Fatalf("billable orders require stable product codes: %v", err)
	}
}

func TestCatalogOrderRejectsWithoutReplay(t *testing.T) {
	var posts atomic.Int32
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/catalog-item-types":
			fmt.Fprint(w, `{"catalogItemTypes":[{"id":1,"code":"test","name":"Test","enabled":true,"type":"workflow","context":"appliance"}]}`)
		case "GET /api/catalog/types/1":
			fmt.Fprint(w, `{"catalogItemType":{"id":1,"optionTypes":[
				{"fieldName":"routers","type":"typeahead"},
				{"fieldName":"hub","id":2,"type":"select","dependsOnCode":"routers"},
				{"fieldName":"secret","type":"password"}]}}`)
		case "GET /api/options/list":
			q := r.URL.Query()
			if q.Get("routers") != "5,7" || q.Get("config.customOptions.routers") != "5,7" || strings.Contains(r.URL.RawQuery, "private") {
				t.Error("expected only the declared router dependency")
			}
			fmt.Fprint(w, `{"data":[{"value":5}]}`)
		case "POST /api/catalog/orders":
			posts.Add(1)
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"msg":"private"}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	defer closeServer()
	_, err := c.SubmitCatalogOrder(t.Context(), CatalogOrderRequest{
		Code: "test", Values: map[string]any{"routers": []int64{5, 7}, "hub": "5", "secret": "private"},
	})
	if posts.Load() != 1 || err == nil || !strings.Contains(err.Error(), "429") || strings.Contains(err.Error(), "private") {
		t.Fatalf("expected one redacted rejection, got %d submissions and %v", posts.Load(), err)
	}
}
