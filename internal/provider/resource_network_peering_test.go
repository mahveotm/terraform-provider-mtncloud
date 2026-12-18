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
	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

func TestPeeringLifecycleWithMockAPI(t *testing.T) {
	t.Setenv("MTN_CLOUD_USERNAME", "")
	t.Setenv("MTN_CLOUD_PASSWORD", "")
	var mu sync.Mutex
	var members, pending []int64
	var deletes, readsAfterDelete, adds, checks int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /api/networks":
			if deletes > 0 {
				readsAfterDelete++
				if readsAfterDelete == 2 {
					members = nil
				}
			}
			if len(members) == 0 {
				fmt.Fprint(w, `{"networks":[]}`)
			} else {
				fmt.Fprint(w, `{"networks":[{"id":7,"labels":["pcx-group:office"]}]}`)
			}
		case "GET /api/networks/routers":
			var routers []client.Router
			for _, id := range members {
				routers = append(routers, client.Router{ID: id, Interfaces: []client.RouterInterface{{Network: client.RouterRef{ID: 7}}}})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"networkRouters": routers})
		case "GET /api/catalog-item-types":
			fmt.Fprint(w, `{"catalogItemTypes":[{"id":1,"code":"pcx-peer","name":"MTN Network Peering","enabled":true,"context":"appliance","type":"workflow"}]}`)
		case "GET /api/catalog/types/1":
			fmt.Fprint(w, `{"catalogItemType":{"id":1,"optionTypes":[
    {"id":1,"fieldName":"pcxAction","type":"radio","required":true},
    {"fieldName":"pcxNewGroup","type":"text","visibleOnCode":"pcxAction:create","requireOnCode":"pcxAction"},
    {"fieldName":"pcxGroup","type":"typeahead","visibleOnCode":"pcxAction:(add|remove|delete)","requireOnCode":"pcxAction"},
    {"fieldName":"pcxRouters","type":"typeahead","visibleOnCode":"pcxAction:(create|add|remove)","requireOnCode":"pcxAction"},
    {"id":2,"fieldName":"pcxDesign","type":"select","visibleOnCode":"pcxAction:create","noBlank":true},
    {"id":3,"fieldName":"pcxHub","type":"select","visibleOnCode":"matchAll::pcxAction:create,pcxDesign:hub","requireOnCode":"pcxAction"}
   ]}}`)
		case "GET /api/options/list":
			switch r.URL.Query().Get("optionTypeId") {
			case "1":
				fmt.Fprint(w, `{"data":[{"value":"create"},{"value":"add"},{"value":"delete"},{"value":"remove"}]}`)
			case "2":
				fmt.Fprint(w, `{"data":[{"value":"mesh"},{"value":"hub"}]}`)
			case "3":
				fmt.Fprint(w, `{"data":[{"value":2}]}`)
			default:
				t.Error("unexpected field")
			}
		case "POST /api/catalog/orders":
			var in struct {
				Order struct {
					Items []struct {
						Config struct {
							PcxAction, PcxHub, PcxDesign, PcxGroup, PcxNewGroup string
							PcxRouters                                          []int64
						}
					}
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.Order.Items) != 1 {
				t.Errorf("invalid order: %v", err)
				return
			}
			cfg := in.Order.Items[0].Config
			switch cfg.PcxAction {
			case "create":
				if cfg.PcxHub != "2" || cfg.PcxDesign != "hub" || cfg.PcxNewGroup != "office" {
					t.Errorf("unexpected order: %+v", cfg)
				}
				members = cfg.PcxRouters
			case "add":
				if cfg.PcxGroup != "office" {
					t.Errorf("wrong group: %+v", cfg)
				}
				adds++
				pending = cfg.PcxRouters
				fmt.Fprint(w, `{"order":{"items":[{"id":13}]}}`)
				return
			case "remove":
				if cfg.PcxGroup != "office" || len(cfg.PcxRouters) != 1 || cfg.PcxRouters[0] != 3 {
					t.Errorf("unexpected removal: %+v", cfg)
				}
				members = []int64{1, 2}
			case "delete":
				if cfg.PcxGroup != "office" {
					t.Errorf("wrong group: %+v", cfg)
				}
				deletes++
			default:
				t.Errorf("unexpected order: %+v", cfg)
			}
			fmt.Fprint(w, `{"order":{"items":[{"id":12}]}}`)
		case "GET /api/catalog/items/13":
			checks++
			switch checks {
			case 1:
				http.Error(w, "unavailable", http.StatusForbidden)
			case 2:
				http.NotFound(w, r)
			default:
				// The workflow succeeds one refresh before the router labels converge.
				if checks == 4 {
					members = append(members, pending...)
				}
				fmt.Fprint(w, `{"item":{"id":13,"execution":{"status":"success"}}}`)
			}
		case "GET /api/catalog/items/12":
			fmt.Fprint(w, `{"item":{"id":12,"execution":{"status":"success"}}}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	config := func(ids string) string {
		return fmt.Sprintf(`
provider "mtncloud" {
 url = %q
 token = "test"
}
resource "mtncloud_network_peering" "office" {
 name = "office"
 design = "hub_and_spoke"
 hub_router_id = 2
 router_ids = [%s]
}
data "mtncloud_network_peering" "office" {
 name = mtncloud_network_peering.office.id
}
`, server.URL, ids)
	}
	resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Steps: []resource.TestStep{
		{Config: strings.Replace(config("1,2,3"), "hub_router_id = 2", "hub_router_id = 3", 1), PlanOnly: true, ExpectError: regexp.MustCompile("unavailable in the current")},
		{Config: config("1,2")},
		{Config: config("1,2,3"), ExpectError: regexp.MustCompile("cannot verify catalog item 13")},
		{RefreshState: true, ExpectError: regexp.MustCompile("catalog item 13 .*pending")},
		{RefreshState: true, ExpectError: regexp.MustCompile("workflow completed")},
		{RefreshState: true, Check: resource.TestCheckResourceAttr("mtncloud_network_peering.office", "router_ids.#", "3")},
		{Config: config("1,2,3"), Check: resource.TestCheckResourceAttr("data.mtncloud_network_peering.office", "router_ids.#", "3")},
		{Config: config("1,2"), Check: resource.TestCheckResourceAttr("data.mtncloud_network_peering.office", "router_ids.#", "2")},
		{ResourceName: "mtncloud_network_peering.office", ImportState: true, ImportStateId: "office/2", ImportStateVerify: true},
	}})
	mu.Lock()
	defer mu.Unlock()
	if adds != 1 || checks != 4 {
		t.Fatalf("expected one add and three recovery reads, got %d and %d checks", adds, checks)
	}
	if deletes != 1 || readsAfterDelete < 2 {
		t.Fatalf("expected one delete followed by label confirmation, got %d deletes and %d reads", deletes, readsAfterDelete)
	}
}
