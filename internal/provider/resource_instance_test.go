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

// Both the lifecycle and cross-version tests use the same API and HCL.
func instanceFixture(t *testing.T, status string) (func(string, string, string, string) string, func() bool) {
	t.Helper()
	for _, key := range []string{"MTN_CLOUD_USERNAME", "MTN_CLOUD_PASSWORD", "MTN_CLOUD_AVAILABILITY_ZONE"} {
		t.Setenv(key, "")
	}
	var mu sync.Mutex
	var vmGone, vmConfirmed, networkGone, networkConfirmed bool
	var registrationCreated, registrationRotated bool
	t.Cleanup(func() {
		if registrationCreated && !registrationRotated {
			t.Error("storage migration did not update the registration")
		}
	})
	var networkVisible bool
	var denyConfirmation bool
	publicIP := ""
	routerReads := 0
	heartbeat := 0
	planID, planName := 5, "small"
	env, team, group := "dev", "one", "web"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "POST /api/storage-buckets", "GET /api/storage-buckets/42", "PUT /api/storage-buckets/42":
			var body struct {
				StorageBucket struct {
					Config struct{ AccessKey, SecretKey string }
				}
			}
			if r.Method != http.MethodGet {
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				key := "fixture"
				if r.Method == http.MethodPut {
					key = "rotation"
					registrationRotated = true
				} else {
					registrationCreated = true
				}
				if body.StorageBucket.Config.AccessKey != key+"-access" || body.StorageBucket.Config.SecretKey != key+"-secret" {
					t.Error("unexpected registration keys")
				}
			}
			fmt.Fprint(w, `{"storageBucket":{"id":42,"name":"existing","bucketName":"archive","config":{"accessKey":"fixture-access","endpoint":"https://storage.example.invalid"}}}`)
		case "GET /api/groups":
			fmt.Fprint(w, `{"meta":{"total":1},"groups":[{"id":1,"name":"site","cloudIds":[2]}]}`)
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
			if status == "failed" || routerReads > 3 {
				t.Error("expected router lookups only for automatic agent selection and floating IP attachment")
			}
			fmt.Fprint(w, `{"networkRouters":[{"id":3,"externalNetwork":{"id":12,"name":"public"},"interfaces":[{"network":{"id":10}}]}]}`)
		case "POST /api/instances":
			vmGone, vmConfirmed = false, false
			if status != "failed" && routerReads != 2 {
				t.Error("missing router lookup for automatic agent selection")
			}
			var body struct {
				ZoneID   int
				Instance struct{ Plan struct{ ID int } }
				Config   struct {
					ResourcePoolID      string
					OSExternalNetworkID string
					NoAgent             bool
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
				len(body.NetworkInterfaces) != 2 || body.NetworkInterfaces[1].PrimaryInterface || body.NetworkInterfaces[1].Network.ID != "network-13" || body.NetworkInterfaces[0].Network.ID != "network-10" || !body.NetworkInterfaces[0].PrimaryInterface ||
				len(body.Volumes) == 0 || !body.Volumes[0].RootVolume || body.Volumes[0].Size != 10 {
				t.Errorf("wrong provisioning payload: %+v", body)
			}

			if status != "failed" {
				if body.Config.OSExternalNetworkID != "pool-42" {
					t.Error("missing project floating pool at creation")
				}
				publicIP = "203.0.113.10"
			}
			if status == "failed" && (len(body.Volumes) != 2 || body.Volumes[1].RootVolume || body.Volumes[1].Size != 25) {
				t.Error("missing data volume")
			}
			fmt.Fprint(w, `{"instance":{"id":7,"status":"provisioning"}}`)
		case "GET /api/networks/13":
			fmt.Fprint(w, `{"network":{"id":13,"site":{"id":1},"zone":{"id":2},"zonePool":{"id":6}}}`)
		case "GET /api/options/openStack/openstackFloatingIpOptions":
			q := r.URL.Query()
			if q.Get("containerId") == "" && (q.Get("zoneId") != "2" || q.Get("resourcePoolId") != "pool-6") {
				t.Error("pool lookup must be project scoped")
			}
			fmt.Fprint(w, `{"data":[{"name":"public","value":"pool-42"}]}`)
		case "PUT /api/containers/14/attach-floating-ip":
			var body struct {
				Config struct{ OSExternalNetworkID string }
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Config.OSExternalNetworkID != "pool-42" || routerReads != 3 {
				t.Error("expected a router check and the selected floating IP pool code")
			}
			publicIP = "203.0.113.10"
			fmt.Fprint(w, `{"success":true}`)
		case "PUT /api/containers/14/detach-floating-ip":
			publicIP = ""
			fmt.Fprint(w, `{"success":true}`)
		case "PUT /api/instances/7/stop":
			status = "stopped"
			fmt.Fprint(w, `{"success":true}`)
		case "PUT /api/instances/7/start":
			status = "running"
			fmt.Fprint(w, `{"success":true}`)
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
			if denyConfirmation {
				denyConfirmation = false
				w.WriteHeader(http.StatusForbidden)
				fmt.Fprint(w, `{"success":false,"msg":"Unauthorized"}`)
				return
			}
			if vmGone {
				vmConfirmed = true
				http.NotFound(w, r)
				return
			}
			fmt.Fprintf(w, `{"instance":{"id":7,"name":"app","shutdownDays":1,"expireDays":2,"status":%q,"group":{"id":1,"name":"site"},"cloud":{"id":2},"config":{"resourcePoolId":"pool-6","noAgent":"%t","createUser":"off"},"instanceType":{"code":"vm"},"plan":{"id":%d,"name":%q},"containers":[14],"containerDetails":[{"internalIp":"10.0.0.2","server":{"id":99,"externalIp":%q}}],"interfaces":[{"network":{"id":13}},{"network":{"id":10},"primaryInterface":"on"}],"layout":{"id":4},"instanceContext":%q,"tags":[{"name":"team","value":%q}],"labels":["managed"]}}`, status, status == "failed", planID, planName, publicIP, env, team)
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
			if vmGone {
				t.Error("repeated instance deletion")
			}
			vmGone = true
			// The first destroy of the resized VM loses read permission
			// after MTN accepts deletion. Terraform must keep its identity.
			denyConfirmation = planID == 12
			status = "running"
			fmt.Fprint(w, `{"success":true}`)
		case "POST /api/networks":
			fmt.Fprint(w, `{"network":{"id":10}}`)
		case "GET /api/network-types":
			fmt.Fprint(w, `{"networkTypes":[{"id":3,"code":"openstackPrivate"}]}`)
		case "GET /api/networks/10":
			if !networkVisible {
				networkVisible = true
				http.NotFound(w, r)
				return
			}
			if networkGone {
				networkConfirmed = true
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, `{"network":{"id":10,"name":"net","site":{"id":1,"name":"site"},"zone":{"id":2},"zonePool":{"id":6,"name":"project"},"type":{"id":3,"code":"openstackPrivate"},"subnets":[{"id":42}],"cidr":"10.0.0.0/24","gateway":"10.0.0.1","labels":["managed"],"dhcpServer":true}}`)
		case "DELETE /api/networks/10":
			if !vmConfirmed {
				t.Error("network deleted before VM confirmation")
			}
			networkGone = true
			fmt.Fprint(w, `{"success":true}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	config := func(environment, tag, sg, extra string) string {
		return fmt.Sprintf(`
provider "mtncloud" {
 url = %q
 token = "test"
 group = "site"
 resource_pool = "pool-6"
 default_labels = ["managed"]
}
resource "mtncloud_instance" "app" {
 name = "app"
 type = "vm"
 plan = "small"
 create_user = false
 shutdown_days = 1
 expire_days = 2
 %s
 additional_network_ids = [13]
 network_id = tonumber(mtncloud_network.net.id)
 environment = %q
 tags = { team = %q }
 security_group = %q
}
resource "mtncloud_network" "net" {
 name = "net"
 type = "openstackPrivate"
 cidr = "10.0.0.0/24"
 gateway = "10.0.0.1"
}
`, server.URL, extra, environment, tag, sg)
	}
	return config, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return networkConfirmed
	}
}

// Run Terraform against state owned by the fake API. Returning success alone
// must not convince the provider that membership or metadata changed.
func TestInstanceLifecycleWithMockAPI(t *testing.T) {
	config, networkConfirmed := instanceFixture(t, "failed")
	const vm = "mtncloud_instance.app"
	initial := config("dev", "one", "web", "")
	updated := config("prod", "two", "admin", "")
	resized := strings.Replace(updated, `plan = "small"`, `plan = "large"`, 1)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config("dev", "one", "web", `install_agent = false
 data_volumes = [{name="logs",size_gb=25}]`), ExpectError: regexp.MustCompile(`(?s)entered failed state.*quota\s+exceeded`)},
			{Config: config("dev", "one", "web", `floating_ip_pool = "public"`), Check: resource.ComposeTestCheckFunc(resource.TestCheckResourceAttr(vm, "install_agent", "true"), resource.TestCheckResourceAttr(vm, "agent_status", "restricted")), ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(vm, plancheck.ResourceActionDestroyBeforeCreate)}}},
			{Config: initial, Check: resource.TestCheckResourceAttr(vm, "external_ip", "")},
			{Config: config("dev", "one", "web", `floating_ip_pool = "public"
 power_state = "stopped"`), Check: resource.ComposeTestCheckFunc(resource.TestCheckResourceAttr(vm, "status", "stopped"), resource.TestCheckResourceAttr(vm, "external_ip", "203.0.113.10"))},
			{Config: config("prod", "two", "admin", `power_state = "running"`), Check: resource.ComposeTestCheckFunc(resource.TestCheckResourceAttr(vm, "status", "running"), resource.TestCheckResourceAttr(vm, "external_ip", ""))},
			{Config: updated, Check: resource.TestCheckResourceAttr(vm, "plan_id", "5"), ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(vm, plancheck.ResourceActionUpdate)}}},
			{Config: strings.Replace(updated, `environment = "prod"`, `environment = "ignored"`, 1), ExpectError: regexp.MustCompile("Instance update not confirmed")},
			{Config: updated, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}},
			{Config: resized, Check: resource.ComposeTestCheckFunc(resource.TestCheckResourceAttr(vm, "plan_id", "12"), resource.TestCheckResourceAttr(vm, "agent_status", "installed"), resource.TestCheckResourceAttr(vm, "agent_version", "4.0.3"))},
			{ResourceName: vm, ImportState: true, ImportStateVerify: true},
			{Config: strings.Replace(resized, "create_user = false", "create_user = false\n create_backup = false", 1), PlanOnly: true, ExpectError: regexp.MustCompile("Unrecorded setting would replace the instance")},
			{ResourceName: "mtncloud_network.net", ImportState: true, ImportStateVerify: true},
			{Config: strings.Replace(resized, `name = "net"`, "name = \"net\"\n resource_pool = \"project\"", 1), PlanOnly: true, ExpectError: regexp.MustCompile("Equivalent project would force replacement")},
			{Config: strings.Replace(resized, `name = "net"`, "name = \"net\"\n resource_pool = terraform_data.later.output", 1) + "\n" + `resource "terraform_data" "later" { input = "project" }`, PlanOnly: true, ExpectError: regexp.MustCompile("Unresolved project would force replacement")},
			{Config: resized, Destroy: true, ExpectError: regexp.MustCompile("could not confirm deletion of instance 7")},
		},
	})
	if !networkConfirmed() {
		t.Error("network removal was not verified")
	}
}

// Settings adoption must never take ownership of an existing VM.
func TestInstanceSettingsLeaveUnmanagedFieldsAndVM(t *testing.T) {
	var mu sync.Mutex
	description := "console"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /api/instances/9":
			fmt.Fprintf(w, `{"instance":{"id":9,"description":%q,"labels":["keep"],"status":"running"}}`, description)
		case "PUT /api/instances/9":
			var body struct{ Instance map[string]string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Instance) != 1 || body.Instance["description"] != "owned" {
				t.Errorf("unexpected settings write: %v %v", body, err)
			}
			description = body.Instance["description"]
			fmt.Fprint(w, `{"success":true}`)
		default:
			t.Errorf("unexpected operation %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()
	config := fmt.Sprintf(`provider "mtncloud" {
 url=%q
 token="test"
}
resource "mtncloud_instance_settings" "vm" {
 instance_id="9"
 description="owned"
}`, server.URL)
	const addr = "mtncloud_instance_settings.vm"
	resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Steps: []resource.TestStep{
		{Config: config, Check: resource.TestCheckResourceAttr(addr, "labels.0", "keep")},
		{Config: config, ResourceName: addr, ImportState: true, ImportStateVerify: true},
		{Config: strings.Replace(config, `description="owned"`, "", 1)},
	}})
}
