package provider

import (
	"context"
	"fmt"
	"os"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type boostCacheOrderResource struct{ vmOrderResource }
type boostCacheModel struct {
	DeleteVM types.Int64 `tfsdk:"delete_instance_id"`
	VMOrderModel
	Version     types.String `tfsdk:"valkey_version"`
	Username    types.String `tfsdk:"admin_username"`
	PasswordWO  types.String `tfsdk:"admin_password_wo"`
	PasswordEnv types.String `tfsdk:"admin_password_env"`
}

func NewBoostCacheOrderResource() resource.Resource {
	return &boostCacheOrderResource{vmOrderResource{label: "Boost Cache", code: client.BoostCacheCode, passwordAttr: "admin_password_wo", newModel: func() vmOrderModel { return &boostCacheModel{} }}}
}
func (r *boostCacheOrderResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_boost_cache_order"
}

const cachePasswordEnv = "MTN_CLOUD_BOOST_CACHE_PASSWORD"

var cacheEnvPattern = regexp.MustCompile("^" + cachePasswordEnv + "(_[A-Z0-9_]+)?$")

func (r *boostCacheOrderResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := vmOrderAttributes(r.code)
	attrs["valkey_version"] = schema.StringAttribute{Required: true, Description: "Explicit Valkey version from the live catalog."}
	attrs["admin_username"] = schema.StringAttribute{Required: true, Description: "Initial administrator username."}
	attrs["admin_password_wo"] = orderPasswordAttribute("admin_password_env")
	attrs["admin_password_env"] = schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString(cachePasswordEnv), Validators: []validator.String{stringvalidator.RegexMatches(cacheEnvPattern, "use MTN_CLOUD_BOOST_CACHE_PASSWORD with an optional uppercase underscore suffix")}, Description: "Name of the password environment variable. Defaults to MTN_CLOUD_BOOST_CACHE_PASSWORD. Only the variable name is stored. Changing its contents does not rotate credentials."}
	resp.Schema = schema.Schema{Description: "Submits and tracks a billable MTN Boost Cache (Valkey) catalog order. All order inputs are immutable. Workflow success does not verify cache connectivity. Destroy requires explicit retention or confirmation of the original VM ID.", Attributes: attrs}
}

func (m *boostCacheModel) request(ctx context.Context, c *client.Client, group, password string) (client.CatalogOrderRequest, error) {
	if password == "" {
		env := m.PasswordEnv.ValueString()
		password = os.Getenv(env)
		if !cacheEnvPattern.MatchString(env) || password == "" {
			return client.CatalogOrderRequest{}, fmt.Errorf("set the Boost Cache password environment variable on the Terraform runner")
		}
	}
	return c.BoostCacheOrder(ctx, client.BoostCacheInput{
		Name: m.Name.ValueString(), Group: group, ResourcePool: m.Pool.ValueString(),
		CloudID: m.Cloud.ValueInt64(), NetworkID: m.Network.ValueInt64(),
		Plan: m.Plan.ValueString(), RootVolumeSize: m.Disk.ValueInt64(),
		ValkeyVersion: m.Version.ValueString(), AdminUsername: m.Username.ValueString(), AdminPassword: password,
	})
}

func (m *boostCacheModel) deleteTarget() types.Int64 { return m.DeleteVM }
