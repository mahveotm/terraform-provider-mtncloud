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
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

// A database product binds its catalog identity to its Terraform settings.
// Never use a credential from another engine when an environment variable is absent.
type databaseProduct struct {
	engine      client.DatabaseEngine
	label       string
	passwordEnv string
	envPattern  *regexp.Regexp
}

func newDatabaseProduct(engine client.DatabaseEngine, label string) databaseProduct {
	env := "MTN_CLOUD_" + strings.ToUpper(label) + "_PASSWORD"
	return databaseProduct{engine: engine, label: label, passwordEnv: env, envPattern: regexp.MustCompile("^" + env + "(_[A-Z0-9_]+)?$")}
}

type databaseOrderResource struct {
	vmOrderResource
	product databaseProduct
}

func (p databaseProduct) resource(newModel func() vmOrderModel) resource.Resource {
	return &databaseOrderResource{
		vmOrderResource: vmOrderResource{label: p.label, code: string(p.engine), passwordAttr: "database_password_wo", newModel: newModel},
		product:         p,
	}
}

type DatabaseOrderModel struct {
	VMOrderModel
	DeleteVM            types.Int64  `tfsdk:"delete_instance_id"`
	DatabaseName        types.String `tfsdk:"database_name"`
	DatabaseUser        types.String `tfsdk:"database_user"`
	PasswordWO          types.String `tfsdk:"database_password_wo"`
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

func (m *DatabaseOrderModel) deleteTarget() types.Int64 { return m.DeleteVM }

func newDatabaseOrderModel() DatabaseOrderModel {
	return DatabaseOrderModel{AllowedCIDRs: types.SetNull(types.StringType), SecurityGroups: types.SetNull(types.StringType), DataVolumes: types.ListNull(types.Int64Type)}
}

func (r *databaseOrderResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + strings.ToLower(r.label) + "_order"
}

func (r *databaseOrderResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := vmOrderAttributes(r.code)
	checkbox := func(description string, value bool) schema.BoolAttribute {
		return schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(value), Description: description}
	}
	nonempty := []validator.String{stringvalidator.LengthAtLeast(1)}
	attrs[strings.ToLower(r.label)+"_version"] = schema.StringAttribute{Required: true, Validators: nonempty, Description: "Exact " + r.label + " version label or value from the standalone catalog form."}
	attrs["allowed_cidrs"] = schema.SetAttribute{Required: true, ElementType: types.StringType, Validators: []validator.Set{setvalidator.SizeAtLeast(1)}, Description: "Client IPv4 network prefixes. Use /32 for one host. Prefixes with host bits and /0 are rejected."}
	attrs["database_name"] = schema.StringAttribute{Optional: true, Validators: nonempty, Description: "Initial database to create."}
	attrs["database_user"] = schema.StringAttribute{Optional: true, Validators: nonempty, Description: "Initial database user. Provide database_password_wo or a password in the runner environment."}
	attrs["database_password_wo"] = orderPasswordAttribute("database_password_env")
	attrs["database_password_env"] = schema.StringAttribute{Optional: true, Validators: []validator.String{stringvalidator.RegexMatches(r.product.envPattern, "use "+r.product.passwordEnv+" with an optional uppercase underscore suffix")}, Description: "Password variable name for database_user. Defaults to " + r.product.passwordEnv + " when a user is requested. Only the variable name is stored."}
	attrs["user_owns_database"] = checkbox("Make the initial user the database owner. Requires database_name and database_user. Defaults to false.", false)
	attrs["require_ssl"] = checkbox("Request encrypted "+r.label+" connections. Defaults to true.", true)
	attrs["use_host_ssl"] = checkbox("Ask MTN to mark the client CIDRs as hostssl. Defaults to false.", false)
	attrs["auto_security_updates"] = checkbox("Enable automatic security updates. Defaults to false.", false)
	attrs["password_expiry_days"] = schema.Int64Attribute{Optional: true, Validators: []validator.Int64{int64validator.AtLeast(0)}, Description: "Password lifetime in days. Omit to use MTN's default. Zero is forwarded explicitly."}
	attrs["security_groups"] = schema.SetAttribute{Optional: true, ElementType: types.StringType, Validators: []validator.Set{setvalidator.ValueStringsAre(nonempty...)}, Description: "Additional project security group names. The project default is retained."}
	attrs["data_volume_sizes_gb"] = schema.ListAttribute{Optional: true, ElementType: types.Int64Type, Validators: []validator.List{listvalidator.ValueInt64sAre(int64validator.AtLeast(1))}, Description: "Additional disk sizes in GiB, in attachment order."}
	description := "Submits and tracks a billable standalone " + r.label + " catalog order. Inputs are immutable. Workflow success does not verify database readiness. Destroy requires explicit retention or confirmation of the original VM ID."
	resp.Schema = schema.Schema{Description: description, Attributes: attrs}
}

func (r *databaseOrderResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m DatabaseOrderModel
	d := &resp.Diagnostics
	d.Append(req.Config.GetAttribute(ctx, path.Root("database_name"), &m.DatabaseName)...)
	d.Append(req.Config.GetAttribute(ctx, path.Root("database_user"), &m.DatabaseUser)...)
	d.Append(req.Config.GetAttribute(ctx, path.Root("database_password_wo"), &m.PasswordWO)...)
	d.Append(req.Config.GetAttribute(ctx, path.Root("database_password_env"), &m.PasswordEnv)...)
	d.Append(req.Config.GetAttribute(ctx, path.Root("user_owns_database"), &m.UserOwnsDatabase)...)
	d.Append(req.Config.GetAttribute(ctx, path.Root("allowed_cidrs"), &m.AllowedCIDRs)...)
	if d.HasError() {
		return
	}

	if m.DatabaseUser.IsNull() && (!m.PasswordEnv.IsNull() || !m.PasswordWO.IsNull()) {
		d.AddError("Missing database user", "A database password requires database_user.")
	}
	if m.UserOwnsDatabase.ValueBool() && (m.DatabaseName.IsNull() || m.DatabaseUser.IsNull()) {
		d.AddError("Missing database ownership inputs", "user_owns_database requires database_name and database_user.")
	}
	if m.AllowedCIDRs.IsUnknown() || m.AllowedCIDRs.IsNull() {
		return
	}
	var prefixes []types.String
	d.Append(m.AllowedCIDRs.ElementsAs(ctx, &prefixes, false)...)
	if d.HasError() {
		return
	}
	var hosts []string
	for _, prefix := range prefixes {
		if !prefix.IsUnknown() {
			hosts = append(hosts, prefix.ValueString())
		}
	}
	if len(hosts) == 0 {
		return
	}
	if _, err := client.DatabaseHosts(hosts); err != nil {
		d.AddError("Invalid "+r.label+" client network", err.Error())
	}
}

func (m *DatabaseOrderModel) databaseRequest(ctx context.Context, c *client.Client, group, password string, product databaseProduct, version types.String) (client.CatalogOrderRequest, error) {
	in := client.DatabaseInput{
		CatalogVMInput: client.CatalogVMInput{
			Name: m.Name.ValueString(), Group: group, ResourcePool: m.Pool.ValueString(),
			CloudID:   m.Cloud.ValueInt64(),
			NetworkID: m.Network.ValueInt64(),
			Plan:      m.Plan.ValueString(), RootVolumeSize: m.Disk.ValueInt64(), Version: version.ValueString(),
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
	if in.DatabaseUser != "" && password != "" {
		in.DatabasePassword = password
	} else if in.DatabaseUser != "" {
		env := firstNonEmpty(m.PasswordEnv.ValueString(), product.passwordEnv)
		if !product.envPattern.MatchString(env) {
			return empty, fmt.Errorf("invalid %s password variable name", product.label)
		}
		in.DatabasePassword = os.Getenv(env)
		if strings.TrimSpace(in.DatabasePassword) == "" {
			return empty, fmt.Errorf("set the %s password environment variable on the Terraform runner", product.label)
		}
	} else if !m.PasswordEnv.IsNull() || password != "" {
		return empty, fmt.Errorf("a database password requires database_user")
	}
	return c.DatabaseOrder(ctx, product.engine, in)
}
