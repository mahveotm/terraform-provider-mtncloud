package client

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestInvoicesRejectForeignPage(t *testing.T) {
	var foreign atomic.Bool
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/whoami" {
			fmt.Fprint(w, `{"user":{"id":7,"account":{"id":41}}}`)
			return
		}
		if r.Method != "GET" || r.URL.Path != "/api/invoices" {
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
			return
		}
		offset := r.URL.Query().Get("offset")
		tenant := 41
		if offset == "1" && foreign.Load() {
			tenant = 42
		}
		fmt.Fprintf(w, `{"invoices":[{"id":1%s,"account":{"id":%d},"refType":"Account","refId":%d,"period":"202601","interval":"month","currency":"NGN","totalPrice":123.000000000000001,"runningPrice":0.123456789012345678,"estimate":true,"summaryInvoice":true,"lastUpdated":"2026-01-02T10:00:00Z"}],"meta":{"total":2,"offset":%s}}`, offset, tenant, tenant, offset)
	}))
	defer s.Close()
	c, err := New(Config{URL: s.URL, Token: "test"})
	if err != nil {
		t.Fatal(err)
	}
	c.httpClient.Transport = s.Client().Transport
	invoices, err := c.ListInvoices(t.Context())
	if err != nil || len(invoices) != 2 || invoices[1].TotalPrice != "123.000000000000001" || invoices[1].RunningPrice != "0.123456789012345678" {
		t.Fatalf("expected both pages at source precision, got %v, %v", invoices, err)
	}
	foreign.Store(true)
	if invoices, err := c.ListInvoices(t.Context()); err == nil || len(invoices) != 0 {
		t.Fatal("accepted partial or cross-tenant invoices")
	}
}
