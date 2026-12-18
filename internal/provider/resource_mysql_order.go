package provider

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

const mysqlPasswordEnv = "MTN_CLOUD_MYSQL_PASSWORD"

var mysqlEnvPattern = regexp.MustCompile("^" + mysqlPasswordEnv + "(_[A-Z0-9_]+)?$")

type mysqlOrderResource struct{ vmOrderResource }

type mysqlOrderModel struct {
	VMOrderModel
	Version             types.String `tfsdk:"mysql_version"`
	DatabaseName        types.String `tfsdk:"database_name"`
	DatabaseUser        types.String `tfsdk:"database_user"`
	PasswordEnv         types.String `tfsdk:"database_password_env"`
	AllowedCIDRs        types.Set    `tfsdk:"allowed_cidrs"`
	UserOwnsDatabase    types.Bool   `tfsdk:"user_owns_database"`
	RequireSSL          types.Bool   `tfsdk:"require_ssl"`
	UseHostSSL          types.Bool   `tfsdk:"use_host_ssl"`
	AutoSecurityUpdates types.Bool   `tfsdk:"auto_security_updates"`
	PasswordExpiryDays  types.Int64  `tfsdk:"password_expiry_days"`
	SecurityGroups      types.Set    `tfsdk:"security_groups"`
	DataVolumes         types.List   `tfsdk:"data_volume_sizes_gb"`
}

func NewMySQLOrderResource() resource.Resource {
	return &mysqlOrderResource{vmOrderResource{label: "MySQL", code: client.MySQLCode, newModel: func() vmOrderModel {
		return &mysqlOrderModel{AllowedCIDRs: types.SetNull(types.StringType), SecurityGroups: types.SetNull(types.StringType), DataVolumes: types.ListNull(types.Int64Type)}
	}}}
}

func (r *mysqlOrderResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mysql_order"
}

func (r *mysqlOrderResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := vmOrderAttributes(r.code)
	checkbox := func(description string, value bool) schema.BoolAttribute {
		return schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(value), Description: description}
	}
	nonempty := []validator.String{stringvalidator.LengthAtLeast(1)}
	attrs["mysql_version"] = schema.StringAttribute{Required: true, Validators: nonempty, Description: "Exact MySQL version label or value from the standalone catalog form."}
	attrs["allowed_cidrs"] = schema.SetAttribute{Required: true, ElementType: types.StringType, Validators: []validator.Set{setvalidator.SizeAtLeast(1)}, Description: "Client IPv4 network prefixes. Use /32 for one host. Prefixes with host bits and /0 are rejected."}
	attrs["database_name"] = schema.StringAttribute{Optional: true, Validators: nonempty, Description: "Initial database to create."}
	attrs["database_user"] = schema.StringAttribute{Optional: true, Validators: nonempty, Description: "Initial database user. Requires a password in the runner environment."}
	attrs["database_password_env"] = schema.StringAttribute{Optional: true, Validators: []validator.String{stringvalidator.RegexMatches(mysqlEnvPattern, "use MTN_CLOUD_MYSQL_PASSWORD with an optional uppercase underscore suffix")}, Description: "Password variable name for database_user. Defaults to MTN_CLOUD_MYSQL_PASSWORD when a user is requested. Only the variable name is stored."}
	attrs["user_owns_database"] = checkbox("Make the initial user the database owner. Requires database_name and database_user. Defaults to false.", false)
	attrs["require_ssl"] = checkbox("Request encrypted MySQL connections. Defaults to true.", true)
	attrs["use_host_ssl"] = checkbox("Ask MTN to mark the client CIDRs as hostssl. Defaults to false.", false)
	attrs["auto_security_updates"] = checkbox("Enable automatic security updates. Defaults to false.", false)
	attrs["password_expiry_days"] = schema.Int64Attribute{Optional: true, Validators: []validator.Int64{int64validator.AtLeast(0)}, Description: "Password lifetime in days. Omit to use MTN's default. Zero is forwarded explicitly."}
	attrs["security_groups"] = schema.SetAttribute{Optional: true, ElementType: types.StringType, Validators: []validator.Set{setvalidator.ValueStringsAre(nonempty...)}, Description: "Additional project security group names. The project default is retained."}
	attrs["data_volume_sizes_gb"] = schema.ListAttribute{Optional: true, ElementType: types.Int64Type, Validators: []validator.List{listvalidator.ValueInt64sAre(int64validator.AtLeast(1))}, Description: "Additional disk sizes in GiB, in attachment order."}
	resp.Schema = schema.Schema{Description: "Submits and tracks a billable standalone MySQL catalog order. Inputs are immutable. Workflow success does not verify database readiness. Destroy only forgets the order after explicit opt-in. Remove the service separately in MTN Cloud to stop billing.", Attributes: attrs}
}

func (r *mysqlOrderResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m mysqlOrderModel
	d := &resp.Diagnostics
	d.Append(req.Config.Get(ctx, &m)...)
	if d.HasError() {
		return
	}
	if m.DatabaseUser.IsNull() && !m.PasswordEnv.IsNull() {
		d.AddError("Missing database user", "database_password_env requires database_user.")
	}
	if m.UserOwnsDatabase.ValueBool() && (m.DatabaseName.IsNull() || m.DatabaseUser.IsNull()) {
		d.AddError("Missing database ownership inputs", "user_owns_database requires database_name and database_user.")
	}
	if m.AllowedCIDRs.IsUnknown() || m.AllowedCIDRs.IsNull() {
		return
	}
	for _, v := range m.AllowedCIDRs.Elements() {
		if v.IsUnknown() {
			return
		}
	}
	var hosts []string
	d.Append(m.AllowedCIDRs.ElementsAs(ctx, &hosts, false)...)
	if _, err := client.MySQLHosts(hosts); err != nil {
		d.AddError("Invalid MySQL client network", err.Error())
	}
}

func (m *mysqlOrderModel) request(ctx context.Context, c *client.Client, group string) (client.CatalogOrderRequest, error) {
	in := client.MySQLInput{
		CatalogVMInput: client.CatalogVMInput{
			Name: m.Name.ValueString(), Group: group, ResourcePool: m.Pool.ValueString(),
			CloudID:   m.Cloud.ValueInt64(),
			NetworkID: m.Network.ValueInt64(),
			Plan:      m.Plan.ValueString(), RootVolumeSize: m.Disk.ValueInt64(), Version: m.Version.ValueString(),
		},
		DatabaseName:        m.DatabaseName.ValueString(),
		DatabaseUser:        m.DatabaseUser.ValueString(),
		UserOwnsDatabase:    m.UserOwnsDatabase.ValueBool(),
		RequireSSL:          m.RequireSSL.ValueBool(),
		UseHostSSL:          m.UseHostSSL.ValueBool(),
		AutoSecurityUpdates: m.AutoSecurityUpdates.ValueBool(),
		PasswordExpiryDays:  m.PasswordExpiryDays.ValueInt64Pointer(),
	}
	var empty client.CatalogOrderRequest
	if m.AllowedCIDRs.ElementsAs(ctx, &in.AllowedCIDRs, false).HasError() ||
		(!m.SecurityGroups.IsNull() && m.SecurityGroups.ElementsAs(ctx, &in.SecurityGroups, false).HasError()) ||
		(!m.DataVolumes.IsNull() && m.DataVolumes.ElementsAs(ctx, &in.DataVolumes, false).HasError()) {
		return empty, fmt.Errorf("provide concrete client networks, security groups and volume sizes")
	}
	if in.DatabaseUser != "" {
		env := firstNonEmpty(m.PasswordEnv.ValueString(), mysqlPasswordEnv)
		if !mysqlEnvPattern.MatchString(env) {
			return empty, fmt.Errorf("invalid MySQL password variable name")
		}
		in.DatabasePassword = os.Getenv(env)
		if strings.TrimSpace(in.DatabasePassword) == "" {
			return empty, fmt.Errorf("set the MySQL password environment variable on the Terraform runner")
		}
	} else if !m.PasswordEnv.IsNull() {
		return empty, fmt.Errorf("database_password_env requires database_user")
	}
	return c.MySQLOrder(ctx, in)
}
