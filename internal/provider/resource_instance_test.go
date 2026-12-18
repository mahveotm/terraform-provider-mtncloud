package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

// Run Terraform against state owned by the fake API. Returning success alone
// must not convince the provider that membership or metadata changed.
func TestInstanceLifecycleWithMockAPI(t *testing.T) {
	for _, key := range []string{"MTN_CLOUD_USERNAME", "MTN_CLOUD_PASSWORD", "MTN_CLOUD_AVAILABILITY_ZONE"} {
		t.Setenv(key, "")
	}
	var mu sync.Mutex
	routerReads := 0
	heartbeat := 0
	planID, planName := 5, "small"
	status, env, team, group := "failed", "dev", "one", "web"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /api/groups":
			fmt.Fprint(w, `{"groups":[{"id":1,"name":"site","cloudIds":[2]}]}`)
		case "GET /api/instance-types":
			fmt.Fprint(w, `{"instanceTypes":[{"code":"vm","defaultLayoutId":4}]}`)
		case "GET /api/instances/service-plans":
			q := r.URL.Query()
			if q.Get("resourcePoolId") != "pool-6" || q.Get("zoneId") != "2" || q.Get("siteId") != "1" || q.Get("layoutId") != "4" {
				t.Error("plan lookup must use the selected project")
			}
			fmt.Fprint(w, `{"plans":[{"id":5,"name":"small","maxStorage":10737418240},{"id":12,"name":"large","maxStorage":10737418240}]}`)
		case "GET /api/options/zonePools":
			fmt.Fprint(w, `{"data":[{"id":6,"name":"project","value":"pool-6"}]}`)
		case "GET /api/networks/routers":
			routerReads++
			if status == "failed" || routerReads > 1 {
				t.Error("expected router lookups only for automatic agent selection")
			}
			fmt.Fprint(w, `{"networkRouters":[{"id":3,"externalNetwork":{"id":12,"name":"public"},"containers":[14],"interfaces":[{"network":{"id":10}}]}]}`)
		case "POST /api/instances":
			if status != "failed" && routerReads != 1 {
				t.Error("missing router lookup for automatic agent selection")
			}
			var body struct {
				ZoneID   int
				Instance struct{ Plan struct{ ID int } }
				Config   struct {
					ResourcePoolID string
					NoAgent        bool
				}
				SecurityGroups    []struct{ ID int }
				NetworkInterfaces []struct {
					Network          struct{ ID string }
					PrimaryInterface bool
				}
				Volumes []struct {
					RootVolume bool
					Size       int
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body.Config.NoAgent != (status == "failed") || body.ZoneID != 2 || body.Instance.Plan.ID != 5 || body.Config.ResourcePoolID != "pool-6" ||
				len(body.SecurityGroups) != 2 || body.SecurityGroups[0].ID != 8 || body.SecurityGroups[1].ID != 11 ||
				len(body.NetworkInterfaces) != 1 || body.NetworkInterfaces[0].Network.ID != "network-10" || !body.NetworkInterfaces[0].PrimaryInterface ||
				len(body.Volumes) != 1 || !body.Volumes[0].RootVolume || body.Volumes[0].Size != 10 {
				t.Errorf("wrong provisioning payload: %+v", body)
			}

			fmt.Fprint(w, `{"instance":{"id":7,"status":"provisioning"}}`)
		case "GET /api/processes":
			fmt.Fprint(w, `{"processes":[{"id":42,"instanceId":7,"status":"failed","events":[{"status":"failed","description":"Prepare disk","error":"quota exceeded"}]}]}`)
		case "GET /api/containers/14":
			// Every refresh and import sees a different timestamp after resize.
			if planID == 12 {
				heartbeat++
				fmt.Fprintf(w, `{"container":{"id":14,"instance":{"id":7},"server":{"id":99,"agentInstalled":true,"agentVersion":"4.0.3","lastAgentUpdate":"2026-01-02T03:%02d:00Z"}}}`, heartbeat)
				return
			}
			fmt.Fprint(w, `{"container":{"id":14,"instance":{"id":7},"server":{"id":99}}}`)
		case "GET /api/servers/99":
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"success":false,"msg":"Unauthorized"}`)
		case "GET /api/instances/7":
			fmt.Fprintf(w, `{"instance":{"id":7,"name":"app","status":%q,"group":{"id":1,"name":"site"},"cloud":{"id":2},"config":{"resourcePoolId":"pool-6","noAgent":"%t","createUser":"off"},"instanceType":{"code":"vm"},"plan":{"id":%d,"name":%q},"containers":[14],"interfaces":[{"network":{"id":10},"primaryInterface":"on"}],"layout":{"id":4},"instanceContext":%q,"tags":[{"name":"team","value":%q}],"labels":["managed"]}}`, status, status == "failed", planID, planName, env, team)
		case "PUT /api/instances/7/resize":
			var body struct {
				Instance struct{ Plan struct{ ID int } }
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body.Instance.Plan.ID != 12 {
				http.Error(w, "unexpected resize plan", http.StatusBadRequest)
				return
			}
			planID, planName = body.Instance.Plan.ID, "large"
			fmt.Fprint(w, `{"success":true}`)
		case "PUT /api/instances/7":
			var body struct {
				Instance struct {
					InstanceContext string
					Tags            []struct{ Name, Value string }
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body.Instance.InstanceContext != "ignored" {
				env = body.Instance.InstanceContext
			}
			for _, tag := range body.Instance.Tags {
				if tag.Name == "team" {
					team = tag.Value
				}
			}
			fmt.Fprint(w, `{"success":true}`)
		case "GET /api/options/zoneSecurityGroup":
			if r.URL.Query().Get("zoneId") != "2" || r.URL.Query().Get("poolId") != "6" {
				t.Error("wrong project scope")
			}
			fmt.Fprint(w, `{"data":[{"id":8,"name":"default"},{"id":9,"name":"admin"},{"id":11,"name":"web"}]}`)
		case "GET /api/instances/7/security-groups":
			fmt.Fprintf(w, `{"securityGroups":[{"name":"default"},{"name":%q}]}`, group)
		case "POST /api/instances/7/security-groups":
			var body struct{ SecurityGroupIDs []int64 }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if fmt.Sprint(body.SecurityGroupIDs) == "[8 9]" {
				group = "admin"
			}
			fmt.Fprint(w, `{"success":true}`)
		case "DELETE /api/instances/7":
			status = "running"
			fmt.Fprint(w, `{"success":true}`)
		case "POST /api/networks":
			fmt.Fprint(w, `{"network":{"id":10}}`)
		case "GET /api/network-types":
			fmt.Fprint(w, `{"networkTypes":[{"id":3,"code":"private"}]}`)
		case "GET /api/networks/10":
			fmt.Fprint(w, `{"network":{"id":10,"name":"net","site":{"id":1,"name":"site"},"zone":{"id":2},"zonePool":{"id":6,"name":"project"},"type":{"id":3,"code":"private"},"cidr":"10.0.0.0/24","gateway":"10.0.0.1","labels":["managed"],"dhcpServer":true}}`)
		case "DELETE /api/networks/10":
			fmt.Fprint(w, `{"success":true}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	config := func(environment, tag, sg, extra string) string {
		return fmt.Sprintf(`
provider "mtncloud" {
 url = %q
 token = "test"
 group = "site"
 resource_pool = "project"
 default_labels = ["managed"]
}
resource "mtncloud_instance" "app" {
 name = "app"
 type = "vm"
 plan = "small"
 create_user = false
 %s
 network_id = tonumber(mtncloud_network.net.id)
 environment = %q
 tags = { team = %q }
 security_group = %q
}
resource "mtncloud_network" "net" {
 name = "net"
 type = "private"
 cidr = "10.0.0.0/24"
 gateway = "10.0.0.1"
}
`, server.URL, extra, environment, tag, sg)
	}
	const vm = "mtncloud_instance.app"
	initial := config("dev", "one", "web", "")
	updated := config("prod", "two", "admin", "")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config("dev", "one", "web", `install_agent = false`), ExpectError: regexp.MustCompile(`(?s)entered failed state.*quota\s+exceeded`)},
			{Config: initial, Check: resource.ComposeTestCheckFunc(resource.TestCheckResourceAttr(vm, "install_agent", "true"), resource.TestCheckResourceAttr(vm, "agent_status", "restricted")), ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(vm, plancheck.ResourceActionDestroyBeforeCreate)}}},
			{Config: updated, Check: resource.TestCheckResourceAttr(vm, "plan_id", "5"), ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(vm, plancheck.ResourceActionUpdate)}}},
			{Config: strings.Replace(updated, `environment = "prod"`, `environment = "ignored"`, 1), ExpectError: regexp.MustCompile("Instance update not confirmed")},
			{Config: updated, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}},
			{Config: strings.Replace(updated, `plan = "small"`, `plan = "large"`, 1), Check: resource.ComposeTestCheckFunc(resource.TestCheckResourceAttr(vm, "plan_id", "12"), resource.TestCheckResourceAttr(vm, "agent_status", "installed"), resource.TestCheckResourceAttr(vm, "agent_version", "4.0.3"))},
			{ResourceName: vm, ImportState: true, ImportStateVerify: true},
			{ResourceName: "mtncloud_network.net", ImportState: true, ImportStateVerify: true},
		},
	})
}
