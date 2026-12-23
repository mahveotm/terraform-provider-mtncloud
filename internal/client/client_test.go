package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestGetGroupByNameUsesBearerTokenAndQuery(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/groups" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Fatalf("missing bearer token: %s", r.Header.Get("Authorization"))
		}
		if r.URL.Query().Get("name") != "MTNNG_CLOUD_AZ_1" || r.URL.Query().Get("max") != "500" {
			t.Fatalf("unexpected query: %s", r.URL.RawQuery)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"meta": map[string]int{"total": 1}, "groups": []map[string]any{
				{"id": 621, "name": "MTNNG_CLOUD_AZ_1", "cloudIds": []int{4}, "location": "Lagos", "active": true},
			},
		})
	}))
	defer server.Close()

	c, err := New(Config{URL: server.URL, Token: "test-token", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	group, err := c.GetGroupByName(context.Background(), "MTNNG_CLOUD_AZ_1")
	if err != nil {
		t.Fatal(err)
	}
	if group.ID != 621 || group.CloudIDs[0] != 4 {
		t.Fatalf("unexpected group: %#v", group)
	}
}

func TestAuthenticateWithUsernamePassword(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/token":
			if r.URL.Query().Get("grant_type") != "password" || r.URL.Query().Get("client_id") != "morph-cli" {
				t.Fatalf("unexpected oauth query: %s", r.URL.RawQuery)
			}
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if r.Form.Get("username") != "user@example.com" || r.Form.Get("password") != "secret" {
				t.Fatalf("unexpected form: %#v", r.Form)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "oauth-token"})
		case "/api/groups":
			if r.Header.Get("Authorization") != "Bearer oauth-token" {
				t.Fatalf("unexpected auth header: %s", r.Header.Get("Authorization"))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"meta": map[string]int{"total": 1}, "groups": []map[string]any{{"id": 1, "name": "group", "cloudIds": []int{2}}}})
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	c, err := New(Config{URL: server.URL, Username: "user@example.com", Password: "secret", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetGroupByName(context.Background(), "group"); err != nil {
		t.Fatal(err)
	}
}

func TestCreateInstancePayloadMatchesProvisioningShape(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/instances" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		instance := payload["instance"].(map[string]any)
		if _, present := instance["labels"]; present {
			t.Error("empty labels must be omitted")
		}
		if _, present := payload["tags"]; present {
			t.Error("empty tags must be omitted")
		}
		config := payload["config"].(map[string]any)
		if payload["taskSetId"] != float64(42) || instance["workflow"] != nil {
			t.Error("expected the provisioning workflow as a top-level taskSetId")
		}
		if instance["name"] != "web-01" || instance["cloud"] != nil || payload["zoneId"] != float64(4) || payload["copies"] != float64(1) || payload["layoutSize"] != float64(1) {
			t.Fatalf("unexpected instance payload: %#v", instance)
		}
		if instance["instanceType"].(map[string]any)["code"] != "MTN-CS10" {
			t.Fatalf("missing instanceType code: %#v", instance)
		}
		if config["resourcePoolId"] != "pool-214" || config["noAgent"] != true || config["createUser"] != false || config["securityGroup"] != nil {
			t.Fatalf("unexpected config payload: %#v", config)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"instance": map[string]any{"id": 123, "name": "web-01", "status": "provisioning"}})
	}))
	defer server.Close()

	c, err := New(Config{URL: server.URL, Token: "test-token", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	workflowID := int64(42)
	created, err := c.ProvisionInstance(context.Background(), CreateInstanceInput{
		WorkflowID: &workflowID,
		Name:       "web-01",
		CloudID:    4, NetworkID: 295, RootVolumeBytes: 10 << 30,
		Type:             "MTN-CS10",
		GroupID:          621,
		LayoutID:         327,
		PlanID:           6923,
		ResourcePoolID:   "pool-214",
		SecurityGroupIDs: []int64{556},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID != 123 {
		t.Fatalf("unexpected created instance: %#v", created)
	}
}

func TestErrorMappingIncludesStatusCode(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"message": "not found"})
	}))
	defer server.Close()

	c, err := New(Config{URL: server.URL, Token: "test-token", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.GetGroupByName(context.Background(), "missing")
	if !IsNotFound(err) {
		t.Fatalf("expected not found APIError, got %T %[1]v", err)
	}
	if err := c.DeleteInstanceAndWait(t.Context(), 7); err != nil {
		t.Fatalf("already absent instance: %v", err)
	}
	passwordClient, err := New(Config{URL: server.URL, Username: "user", Password: "password"})
	if err != nil {
		t.Fatal(err)
	}
	if err := passwordClient.DeleteInstanceAndWait(t.Context(), 7); err == nil || !strings.Contains(err.Error(), "authenticate") {
		t.Fatalf("OAuth 404 must not confirm deletion: %v", err)
	}
}

func TestGatewayPageCannotConfirmMutationOrDeletion(t *testing.T) {
	for _, status := range []int{http.StatusBadGateway, http.StatusOK, http.StatusNotFound, http.StatusTooManyRequests} {
		w := httptest.NewRecorder()
		w.WriteHeader(status)
		_, _ = w.WriteString("  <!DOCTYPE html><title>reflected-value</title>")
		resp := w.Result()
		err := decodeResponse(resp, nil)
		_ = resp.Body.Close()
		if err == nil || IsNotFound(err) || strings.Contains(err.Error(), "reflected-value") {
			t.Fatalf("unexpected gateway result for HTTP %d: %v", status, err)
		}
		if status == http.StatusTooManyRequests || status == http.StatusBadGateway {
			if api, ok := err.(*APIError); !ok || api.StatusCode != status {
				t.Fatalf("pollers cannot recognize gateway status: %v", err)
			}
		}
	}
}

func TestMutationRefusedWithHTTP200(t *testing.T) {
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "msg": "refused", "errors": map[string]string{"network": "required"}})
	})
	defer closeServer()
	err := c.DeleteInstance(t.Context(), 7)
	if api, ok := err.(*APIError); !ok || api.Message != "refused (map[network:required])" || api.StatusCode != 200 {
		t.Fatalf("expected API refusal, got %v", err)
	}
}

func TestPricePolicyRefusalOmitsEchoedFields(t *testing.T) {
	w := httptest.NewRecorder()
	w.WriteHeader(http.StatusBadRequest)
	_, _ = w.WriteString(`{"msg":"refused","errors":{"policyErrorMessage":"Requested resources will exceed price policy limits by NGN12,345.67","servicePlan":"private"}}`)
	resp := w.Result()
	defer resp.Body.Close()
	err := decodeResponse(resp, nil)
	if err == nil || !strings.Contains(err.Error(), "NGN 12,345.67") || !strings.Contains(err.Error(), "over the limit") || strings.Contains(err.Error(), "private") {
		t.Fatalf("unexpected price refusal: %v", err)
	}
	message := extractMessage(map[string]any{"errors": map[string]any{"policyErrorMessage": "Price policy refused private request"}})
	if !strings.Contains(message, "price policy") || strings.Contains(message, "private") {
		t.Fatalf("unexpected price refusal without an amount: %s", message)
	}
}

func TestForbiddenDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		kind                  ForbiddenKind
		body, hint, reference string
	}{
		{ForbiddenAPI, `{"success":false,"msg":"Access restricted to administrators secret"}`, "account role", "req-1234"},
		{ForbiddenFirewall, `<h1>Access&nbsp;<em>Restricted</em></h1>Reference ID:<b>abc-1234</b> secret`, "web firewall", "abc-1234"},
		{ForbiddenFirewall, `{"error":"Blocked By WAF","token":"secret"}`, "web firewall", "req-1234"},
		{ForbiddenUnknown, `<script>Access Restricted</script>Proxy denied secret`, "proxy", "req-1234"},
	} {
		t.Run(string(tc.kind)+"/"+tc.reference, func(t *testing.T) {
			c, closeServer := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("X-Request-ID", "req-1234")
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(tc.body))
			})
			defer closeServer()
			_, err := c.GetGroupByName(t.Context(), "secret")
			var api *APIError
			if !errors.As(err, &api) || api.StatusCode != 403 || api.Forbidden != tc.kind || api.Body != nil || api.Reference != tc.reference {
				t.Fatalf("unexpected denial: %v", err)
			}
			msg := err.Error()
			if !strings.Contains(msg, "GET /api/groups") || !strings.Contains(msg, tc.hint) || !strings.Contains(msg, tc.reference) || strings.Contains(msg, "secret") {
				t.Fatalf("unsafe or incomplete diagnostic: %q", msg)
			}
		})
	}
}

func TestMTNResponseFlags(t *testing.T) {
	var vm Instance
	if err := json.Unmarshal([]byte(`{"config":{"noAgent":" ON ","createUser":0},"name":"off"}`), &vm); err != nil {
		t.Fatal(err)
	}
	if vm.Config.NoAgent == nil || !*vm.Config.NoAgent || vm.Config.CreateUser == nil || *vm.Config.CreateUser || vm.Name != "off" {
		t.Fatal("expected checkbox on, numeric false and an unchanged name")
	}
	var net Network
	if err := json.Unmarshal([]byte(`{"dhcpServer":"Yes","assignPublicIp":"no","active":null}`), &net); err != nil {
		t.Fatal(err)
	}
	if net.Active != nil || net.DHCPServer == nil || !*net.DHCPServer || net.AssignPublicIP == nil || *net.AssignPublicIP {
		t.Fatal("optional flags must distinguish null from false")
	}
	err := json.Unmarshal([]byte(`{"config":{"noAgent":"secret"}}`), &vm)
	if err == nil || !strings.Contains(err.Error(), "noAgent") || strings.Contains(err.Error(), "secret") {
		t.Fatalf("expected a safe field-specific flag error, got %v", err)
	}
}

func TestMutationSuccessFlag(t *testing.T) {
	for _, value := range []string{`"off"`, `0`, `"unknown"`, `2`, `null`, `off`, `"1"`} {
		resp := httptest.NewRecorder()
		_, _ = resp.WriteString(`{"success":` + value + `}`)
		result := resp.Result()
		err := decodeResponse(result, nil)
		_ = result.Body.Close()
		if (err == nil) != (value == `"1"`) {
			t.Errorf("unexpected result for success=%s: %v", value, err)
		}
	}
}

func TestRotatedToken(t *testing.T) {
	file := t.TempDir() + "/token"
	write := func(value string) {
		if err := os.WriteFile(file, []byte(value), 0600); err != nil {
			t.Error(err)
		}
	}
	write("expired")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer expired" {
			write("fresh\n")
			w.WriteHeader(401)
			return
		}
		if r.Header.Get("Authorization") != "Bearer fresh" {
			t.Error("unexpected token")
		}
		w.WriteHeader(204)
	}))
	defer srv.Close()
	c, err := New(Config{URL: srv.URL, TokenFile: file, MaxRetries: -1})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.get(t.Context(), "/whoami", nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestRotatedTokenCannotReplayWriteInAnotherTenant(t *testing.T) {
	file := t.TempDir() + "/token"
	if err := os.WriteFile(file, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	var writes, checks atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/whoami" {
			// A throttled renewal must retry identity, never the pending write.
			if checks.Add(1) == 2 {
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			tenant := 41
			if r.Header.Get("Authorization") != "Bearer first" {
				tenant = 42
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"user": map[string]any{
				"id": 9, "account": map[string]int{"id": tenant}, "linuxPassword": "reflected",
			}})
			return
		}
		writes.Add(1)
		if err := os.WriteFile(file, []byte("other"), 0600); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	c, err := New(Config{URL: srv.URL, TokenFile: file, ExpectedTenantID: 41, AllowedPrincipalIDs: []int64{9}})
	if err != nil {
		t.Fatal(err)
	}
	c.httpClient.Transport = srv.Client().Transport
	if err := c.VerifyIdentity(t.Context()); err != nil {
		t.Fatal(err)
	}
	// A failed renewal must not publish an unchecked token to the next caller.
	for range 2 {
		err := c.DeleteInstance(t.Context(), 7)
		if err == nil || !strings.Contains(err.Error(), "expected_tenant_id") || strings.Contains(err.Error(), "reflected") {
			t.Fatalf("unexpected identity result: %v", err)
		}
	}
	if writes.Load() != 1 {
		t.Fatalf("expected only the original refused write, got %d", writes.Load())
	}
}

func TestMonitoringGroupReconciliationRejectsAmbiguousResponses(t *testing.T) {
	var accepted atomic.Bool
	c, closeServer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if accepted.Load() {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if r.URL.Path == "/api/monitoring/groups/81" {
				_, _ = w.Write([]byte(`{"checkGroup":{"id":81}}`))
				return
			}
			_, _ = w.Write([]byte(`{"success":true}`))
		case http.MethodDelete:
			accepted.Store(true)
			w.WriteHeader(http.StatusAccepted)
		case http.MethodPost:
			_, _ = w.Write([]byte(`{"checkGroup":{"id":81,"minHappy":"invalid"}}`))
		}
	})
	defer closeServer()
	if _, err := c.GetMonitoringGroupByName(t.Context(), "probe"); err == nil || IsNotFound(err) {
		t.Errorf("missing inventory confirmed absence: %v", err)
	}
	if _, err := c.ListContacts(t.Context()); err == nil {
		t.Error("missing inventory accepted as empty")
	}
	if err := c.DeleteMonitoringGroup(t.Context(), 81); err == nil || !accepted.Load() {
		t.Error("accepted delete without confirmed absence")
	}
	if _, err := c.CreateMonitoringGroup(t.Context(), MonitoringGroupInput{Name: "probe"}); err == nil || !strings.Contains(err.Error(), "ID 81") {
		t.Errorf("lost recovery ID: %v", err)
	}
}
