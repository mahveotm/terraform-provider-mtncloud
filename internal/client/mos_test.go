package client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A tenant can have multiple visible credentials. Picking the first could
// silently redirect the next destroy to another user's storage account.
func TestMOSRejectsAmbiguousCypherKeys(t *testing.T) {
	t.Setenv("MTN_MOS_ACCESS_KEY", "")
	t.Setenv("MTN_MOS_SECRET_KEY", "")
	t.Setenv("MTN_MOS_ENDPOINT", "https://mos.example")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/whoami":
			fmt.Fprint(w, `{"user":{"account":{"name":"My Tenant"}}}`)
		case "/api/cypher":
			fmt.Fprint(w, `{"cyphers":[
 {"id":1,"itemKey":"secret/MOS-mytenant_a_access_key"},
 {"id":2,"itemKey":"secret/MOS-mytenant_a_secret_key"},
 {"id":3,"itemKey":"secret/MOS-mytenant_b_access_key"},
 {"id":4,"itemKey":"secret/MOS-mytenant_b_secret_key"}]}`)
		default:
			t.Error("must not read a secret until credentials are unambiguous")
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	c, err := New(Config{URL: server.URL, Token: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.MOS(context.Background()); err == nil || !strings.Contains(err.Error(), "multiple MOS") {
		t.Fatalf("expected ambiguous credentials, got %v", err)
	}
}
