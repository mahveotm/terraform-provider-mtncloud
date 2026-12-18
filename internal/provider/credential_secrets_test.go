package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

// Exercise the real protocol boundary. Terraform nulls write-only arguments
// in the plan, so a mapper using only the plan would send an empty password.
func TestEphemeralCredentialRotation(t *testing.T) {
	for _, key := range []string{"MTN_CLOUD_USERNAME", "MTN_CLOUD_PASSWORD", "MTN_CLOUD_TOKEN_FILE"} {
		t.Setenv(key, "")
	}
	var writes atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/cypher/secret/app/v1", "GET /api/cypher/secret/app/v2":
			version := r.URL.Path[len(r.URL.Path)-1:]
			fmt.Fprintf(w, `{"cypher":{"id":3,"itemKey":"secret/app/v%s"},"data":"test-only-%s"}`, version, version)
			return
		case "POST /api/credentials", "PUT /api/credentials/7":
			var body struct{ Credential struct{ Password string } }
			n := writes.Add(1)
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.Credential.Password != fmt.Sprintf("test-only-%d", n) || (n == 1) != (r.Method == "POST") {
				t.Error("unexpected credential write")
			}
		case "GET /api/credentials/7", "DELETE /api/credentials/7":
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		fmt.Fprint(w, `{"credential":{"id":7,"type":{"code":"username-password"},"name":"app","username":"svc","enabled":true}}`)
	}))
	defer server.Close()
	const addr = "mtncloud_credential.app"
	step := func(version int) resource.TestStep {
		return resource.TestStep{
			Config: fmt.Sprintf(`provider "mtncloud" {
 url = %q
 token = "test"
}
ephemeral "mtncloud_cypher_secret" "app" { key = "app/v%d" }
resource "mtncloud_credential" "app" {
 name = "app"
 type = "username-password"
 username = "svc"
 password_wo = ephemeral.mtncloud_cypher_secret.app.value
 password_wo_version = %d
}`, server.URL, version, version),
			Check: resource.ComposeTestCheckFunc(resource.TestCheckResourceAttr(addr, "id", "7"),
				resource.TestCheckResourceAttr(addr, "password_wo_version", fmt.Sprint(version)),
				resource.TestCheckNoResourceAttr(addr, "password"), resource.TestCheckNoResourceAttr(addr, "password_wo")),
		}
	}
	resource.UnitTest(t, resource.TestCase{
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_11_0)},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    []resource.TestStep{step(1), step(2)},
	})
	if writes.Load() != 2 {
		t.Errorf("expected one create and one rotation, got %d writes", writes.Load())
	}
}
