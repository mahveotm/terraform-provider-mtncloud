package provider

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

// Only create a standalone group within an explicitly selected project.
func TestAccIsolatedSecurityGroup(t *testing.T) {
	if os.Getenv("MTN_ACCEPTANCE_NETWORKING") != "1" {
		t.Skip("run the networking suite explicitly")
	}
	name := accName("sg")
	const addr = "mtncloud_security_group.test"
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			if os.Getenv("MTN_CLOUD_GROUP") == "" || os.Getenv("MTN_CLOUD_RESOURCE_POOL") == "" {
				t.Fatal("missing group or resource pool")
			}
			t.Log("Disposable names:", name)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: testAccProviderConfig + fmt.Sprintf(`
resource "mtncloud_security_group" "test" {
 name = %q
 description = "Unattached acceptance group"
 active = true
}`, name), Check: resource.ComposeAggregateTestCheckFunc(
				accTrack(t, addr, (*client.Client).GetSecurityGroup),
				resource.TestCheckResourceAttr(addr, "name", name),
				resource.TestCheckResourceAttr(addr, "active", "true"),
			)},
			{ResourceName: addr, ImportState: true, ImportStateVerify: true},
		},
	})
}

func TestSecurityGroupPlacementAndDescription(t *testing.T) {
	var r securityGroupResource
	r.defaults = &mtnCloudProviderData{ResourcePool: "pool-1"}
	var d diag.Diagnostics
	r.checkScope(&d)
	if !d.HasError() {
		t.Fatal("project without a group must not create an unscoped group")
	}
	m := securityGroupResourceModel{Description: types.StringValue("")}
	g := &client.SecurityGroup{ID: 1}
	setSecurityGroupState(&m, g)
	if !m.Description.Equal(types.StringValue("")) {
		t.Fatal("lost configured empty description")
	}
	m.Description = types.StringValue("prior")
	setSecurityGroupState(&m, g)
	if !m.Description.IsNull() {
		t.Fatal("masked description drift")
	}
}
