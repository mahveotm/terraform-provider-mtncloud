package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestBoostCacheOrderWithMockAPI(t *testing.T) {
	const addr = "mtncloud_boost_cache_order.test"
	const secret = "Synthetic-Password-42!"
	t.Setenv("MTN_CLOUD_USERNAME", "")
	t.Setenv("MTN_CLOUD_PASSWORD", "")
	t.Setenv("MTN_CLOUD_BOOST_CACHE_PASSWORD_TEST", secret)
	var posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.RawQuery, "Synthetic-Password") {
			t.Error("credential in query")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/instances":
			fmt.Fprint(w, `{"instances":[]}`)
		case "GET /api/groups":
			fmt.Fprint(w, `{"groups":[{"id":1,"name":"site","cloudIds":[2]}]}`)
		case "GET /api/options/zonePools":
			fmt.Fprint(w, `{"data":[{"id":6,"name":"project","value":"pool-6"}]}`)
		case "GET /api/networks/10":
			fmt.Fprint(w, `{"network":{"id":10,"site":{"id":1},"zone":{"id":2},"zonePool":{"id":6},"active":true}}`)
		case "GET /api/catalog-item-types":
			fmt.Fprint(w, `{"catalogItemTypes":[{"id":8,"name":"MTN Boost Cache","code":"Valkey01","enabled":true,"context":"appliance","type":"workflow"}]}`)
		case "GET /api/catalog/types/8":
			fmt.Fprint(w, `{"catalogItemType":{"id":8,"optionTypes":[
 {"fieldName":"group-vpn","type":"group"},{"fieldName":"cloud","type":"cloud"},
 {"fieldName":"resourcepool","type":"resourcePool"},{"fieldName":"name","type":"text"},
 {"id":11,"fieldName":"plan","type":"select","dependsOnCode":"resourcepool"},
 {"id":12,"fieldName":"valkeyVersion","type":"select","noBlank":true},
 {"fieldName":"volumes","type":"diskManager"},{"fieldName":"networks","type":"networkManager"},
 {"fieldName":"adminUsername","type":"text"},{"fieldName":"adminPassword","type":"password","required":true}
 ]}}`)
		case "GET /api/options/list":
			q := r.URL.Query()
			if q.Get("optionTypeId") == "11" && q.Get("resourcepool") == "pool-6" {
				fmt.Fprint(w, `{"data":[{"name":"small","value":5}]}`)
			} else if q.Get("optionTypeId") == "12" {
				fmt.Fprint(w, `{"data":[{"name":"Valkey","value":"9.1.4"}]}`)
			} else {
				t.Error("unexpected option or placement")
			}
		case "POST /api/catalog/orders":
			posts.Add(1)
			var body struct {
				Order struct {
					Items []struct {
						Config struct {
							Plan                        int
							AdminPassword, ResourcePool string
							Volumes                     []struct {
								RootVolume bool
								Size       int
							}
							Networks []struct {
								PrimaryInterface bool
								Network          struct{ ID string }
							}
						}
					}
				}
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Order.Items) != 1 {
				t.Error("invalid order")
				return
			}
			cfg := body.Order.Items[0].Config
			if cfg.AdminPassword != secret || cfg.Plan != 5 || cfg.ResourcePool != "pool-6" ||
				len(cfg.Volumes) != 1 || !cfg.Volumes[0].RootVolume || cfg.Volumes[0].Size != 20 ||
				len(cfg.Networks) != 1 || !cfg.Networks[0].PrimaryInterface || cfg.Networks[0].Network.ID != "network-10" {
				t.Error("unexpected Boost Cache order payload")
			}
			fmt.Fprint(w, `{"order":{"items":[{"id":91}]}}`)
		case "GET /api/catalog/items/91":
			fmt.Fprint(w, `{"item":{"id":91,"type":{"id":8,"code":"Valkey01","name":"MTN Boost Cache"},"status":"ORDERED","execution":{"id":92,"status":"success"}}}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	config := fmt.Sprintf(`
provider "mtncloud" {
 url = %q
 token = "test"
}
resource "mtncloud_boost_cache_order" "test" {
 name = "cachetest"
 group = "site"
 resource_pool = "project"
 cloud_id = 2
 network_id = 10
 plan = "small"
 root_volume_size_gb = 20
 valkey_version = "9.1.4"
 admin_username = "cacheadmin"
 admin_password_env = "MTN_CLOUD_BOOST_CACHE_PASSWORD_TEST"
 allow_forget = false
}
`, server.URL)
	resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Steps: []resource.TestStep{
		{Config: config, Check: resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(addr, "id", "91"),
			resource.TestCheckResourceAttr(addr, "execution_status", "success"),
			resource.TestCheckResourceAttr(addr, "admin_password_env", "MTN_CLOUD_BOOST_CACHE_PASSWORD_TEST"),
		)},
		{Config: strings.Replace(config, "cachetest", "newcache", 1), PlanOnly: true, ExpectError: regexp.MustCompile("Immutable Boost Cache order")},
		{ResourceName: addr, ImportState: true, ImportStateId: "91", ImportStateVerify: true, ImportStateVerifyIgnore: []string{"name", "group", "resource_pool", "cloud_id", "network_id", "plan", "root_volume_size_gb", "valkey_version", "admin_username", "admin_password_env", "allow_forget"}},
		{Config: strings.Replace(config, "allow_forget = false", "allow_forget = true", 1)},
	}})
	if posts.Load() != 1 {
		t.Fatalf("expected one submission, got %d", posts.Load())
	}
}
