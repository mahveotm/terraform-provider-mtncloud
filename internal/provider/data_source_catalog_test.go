package provider

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestCatalogDiscovery(t *testing.T) {
	for _, key := range []string{"MTN_CLOUD_USERNAME", "MTN_CLOUD_PASSWORD"} {
		t.Setenv(key, "")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected %s", r.Method)
			w.WriteHeader(405)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/apps":
			fmt.Fprint(w, `{"apps":[{"id":1,"name":"db"},{"id":2,"name":"db"}],"meta":{"total":2}}`)
		case "/api/catalog/items/12":
			fmt.Fprint(w, `{"item":{"id":12,"execution":{"id":17,"status":"success"}}}`)
		case "/api/job-executions/17":
			fmt.Fprint(w, `{"jobExecution":{"id":17,"status":"success","process":{"status":"complete","appId":1}}}`)
		case "/api/apps/2":
			fmt.Fprint(w, `{"app":{"id":2,"instances":[{"id":42}],"appTiers":[]}}`)
		case "/api/apps/1":
			fmt.Fprint(w, `{"app":{"id":1,"name":"db","status":"running","appTiers":[{"tier":{"name":"db"},"appInstances":[{"instance":{"id":42}}]}]}}`)
		case "/api/instances/42":
			fmt.Fprint(w, `{"instance":{"id":42,"status":"running","cloud":{"id":3},"config":{"resourcePoolId":"pool-8"},"interfaces":[{"network":{"id":9}}]}}`)
		case "/api/networks/9":
			fmt.Fprint(w, `{"network":{"id":9,"zone":{"id":3},"zonePool":{"id":8}}}`)
		case "/api/catalog-item-types":
			if r.URL.Query().Get("offset") == "0" {
				fmt.Fprint(w, `{"catalogItemTypes":[{"id":4,"name":"Z","code":"older"}],"meta":{"offset":0,"total":2}}`)
			} else {
				fmt.Fprint(w, `{"catalogItemTypes":[{"id":5,"name":"Cache","code":"cache","enabled":"on"}],"meta":{"offset":1,"total":2}}`)
			}
		case "/api/catalog/types/5":
			fmt.Fprint(w, `{"catalogItemType":{"id":5,"form":{"fieldGroups":[{"options":[{"id":9,"fieldName":"plan","type":"select","required":1,"dependsOnCode":"resourcepool"}]}]},"optionTypes":[{"id":2,"fieldName":"group","type":"group","displayOrder":1},{"id":1,"fieldName":"secret","type":"password","defaultValue":"never-copy","displayOrder":2}]}}`)
		case "/api/groups":
			fmt.Fprint(w, `{"meta":{"total":1},"groups":[{"id":2,"name":"group","cloudIds":[3]}]}`)
		case "/api/options/zonePools":
			fmt.Fprint(w, `{"data":[{"id":8,"name":"project","value":"pool-8"}]}`)
		case "/api/options/list":
			q := r.URL.Query()
			if q.Get("catalogItemTypeId") != "5" || q.Get("optionTypeId") != "9" || q.Get("resourcepool") != "pool-8" || q.Get("cloud") != "3" || q.Get("group") != "2" {
				t.Error("missing catalog placement")
			}
			fmt.Fprint(w, `{"data":[{"name":"small","value":9007199254740993}]}`)
		case "/api/catalog/items":
			fmt.Fprint(w, `{"items":[{"id":10,"name":"order","status":"ORDERED"},{"id":11,"name":"order","execution":{"id":17,"status":"success"}}]}`)
		case "/api/catalog/items/10":
			fmt.Fprint(w, `{"item":{"id":10,"name":"order","status":"ORDERED","execution":null}}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	provider := fmt.Sprintf(`provider "mtncloud" {
 url = %q
 token = "test"
 group = "group"
 resource_pool = "project"
}
`, server.URL)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: provider + `data "mtncloud_catalog_options" "invalid" {
 item_code = "cache"
 field = "plan"
 form_values = { secret = "not-a-choice" }
}`, ExpectError: regexp.MustCompile("form_values must contain")},
			{Config: provider + `data "mtncloud_catalog_order" "bad" { name = "order" }`, ExpectError: regexp.MustCompile("Ambiguous catalog order")},
			{Config: provider + `data "mtncloud_app" "wrong" {
 id = 2
 order_id = 12
}`, ExpectError: regexp.MustCompile("differs from the supplied reference")},
			{Config: provider + `data "mtncloud_app" "inconsistent" { id = 2 }`, ExpectError: regexp.MustCompile("membership disagrees")},
			{Config: provider + `data "mtncloud_apps" "all" {}
data "mtncloud_app" "linked" {
 order_id = 12
 expected_instance_ids = [41]
}
data "mtncloud_app" "direct" { id = 1 }
data "mtncloud_catalog_items" "all" {}
data "mtncloud_catalog_item" "cache" { code = "cache" }
data "mtncloud_catalog_options" "plans" {
 item_id = data.mtncloud_catalog_item.cache.id
 field = "plan"
}
data "mtncloud_catalog_orders" "done" { execution_status = "SUCCESS" }
data "mtncloud_catalog_order" "prior" { id = 10 }
`, Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("data.mtncloud_apps.all", "apps.#", "2"),
				resource.TestCheckResourceAttr("data.mtncloud_app.linked", "id", "1"),
				resource.TestCheckResourceAttr("data.mtncloud_app.linked", "provisioning_status", "drifted"),
				resource.TestCheckTypeSetElemAttr("data.mtncloud_app.linked", "added_instance_ids.*", "42"),
				resource.TestCheckTypeSetElemAttr("data.mtncloud_app.linked", "missing_instance_ids.*", "41"),
				resource.TestCheckResourceAttr("data.mtncloud_app.direct", "provisioning_status", "running"),
				resource.TestCheckResourceAttr("data.mtncloud_catalog_items.all", "items.0.name", "Cache"),
				resource.TestCheckResourceAttr("data.mtncloud_catalog_item.cache", "inputs.#", "3"),
				resource.TestCheckResourceAttr("data.mtncloud_catalog_item.cache", "inputs.0.required", "true"),
				resource.TestCheckResourceAttr("data.mtncloud_catalog_options.plans", "options.0.value", "9007199254740993"),
				resource.TestCheckResourceAttr("data.mtncloud_catalog_orders.done", "orders.0.execution_id", "17"),
				resource.TestCheckNoResourceAttr("data.mtncloud_catalog_order.prior", "execution_id"),
			)},
		},
	})
}
