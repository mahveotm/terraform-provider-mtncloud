package provider

import (
	"context"
	"fmt"
	"os"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type AdminOrderInput struct {
	Version types.String `tfsdk:"version"`
	User    types.String `tfsdk:"admin_username"`
	Secret  types.String `tfsdk:"admin_password_wo"`
	Env     types.String `tfsdk:"admin_password_env"`
	Groups  types.Set    `tfsdk:"security_groups"`
}

func newAdminOrderInput() AdminOrderInput {
	return AdminOrderInput{Groups: types.SetNull(types.StringType)}
}

func addAdminOrderAttributes(a map[string]schema.Attribute, env string, requireGroups bool) {
	a["version"] = schema.StringAttribute{Required: true, Description: "Exact catalog version label or value for this engine."}
	a["admin_username"] = schema.StringAttribute{Required: true, Description: "Administrator login."}
	a["admin_password_wo"] = orderPasswordAttribute("admin_password_env")
	a["admin_password_env"] = schema.StringAttribute{Optional: true, Description: "Runner variable containing the creation password. Defaults to " + env + ".", Validators: []validator.String{stringvalidator.RegexMatches(regexp.MustCompile("^"+env+"(_[A-Z0-9_]+)?$"), "use "+env+" or a suffixed variant")}}
	a["security_groups"] = schema.SetAttribute{Optional: !requireGroups, Required: requireGroups, ElementType: types.StringType, Validators: []validator.Set{setvalidator.SizeAtLeast(1)}, Description: "Additional project security groups. The project default remains attached."}
}
func (m *AdminOrderInput) values(ctx context.Context, base *CatalogOrderModel, group, password, defaultEnv string) (client.CatalogVMInput, string, error) {
	in := client.CatalogVMInput{Group: group, ResourcePool: base.Pool.ValueString(), Name: base.Name.ValueString(), Plan: base.Plan.ValueString(), Version: m.Version.ValueString(), CloudID: base.Cloud.ValueInt64(), NetworkID: base.Network.ValueInt64(), RootVolumeSize: base.Disk.ValueInt64()}
	if !m.Groups.IsNull() && m.Groups.ElementsAs(ctx, &in.SecurityGroups, false).HasError() {
		return in, "", fmt.Errorf("invalid security groups")
	}
	if password == "" {
		env := firstNonEmpty(m.Env.ValueString(), defaultEnv)
		password = os.Getenv(env)
		if password == "" {
			return in, "", fmt.Errorf("set %s or provide admin_password_wo", env)
		}
	}
	return in, password, nil
}
