package provider

import (
	"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Verify placement against a caller-owned fixture without provisioning a VM.
func TestAccComputePlacement(t *testing.T) {
	id := os.Getenv("MTN_ACCEPTANCE_INSTANCE_ID")
	network := os.Getenv("MTN_ACCEPTANCE_NETWORK_ID")
	if id == "" && network == "" {
		resource.Test(t, resource.TestCase{
			PreCheck:                 func() { testAccPreCheck(t) },
			ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
			Steps: []resource.TestStep{{Config: testAccProviderConfig + `
data "mtncloud_instances" "test" {
  lifecycle {
    postcondition {
      condition = length(self.instances) == length(distinct([for vm in self.instances : vm.id])) && alltrue([for vm in self.instances : vm.id > 0])
      error_message = "Invalid or duplicate instance identity."
    }
  }
}
`, Check: resource.TestCheckResourceAttrSet("data.mtncloud_instances.test", "instances.#")}},
		})
		return
	}
	for _, raw := range []string{id, network} {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 || strconv.FormatInt(n, 10) != raw {
			t.Fatal("expected positive decimal fixture IDs")
		}
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: testAccProviderConfig + fmt.Sprintf(`
data "mtncloud_instance" "test" {
  id = %s
  lifecycle {
    postcondition {
      condition = self.id == %s && contains(self.network_ids, %s)
      error_message = "Instance or network mismatch."
    }
  }
}
`, id, id, network),
			Check: resource.TestCheckResourceAttrSet("data.mtncloud_instance.test", "status"),
		}},
	})
}
