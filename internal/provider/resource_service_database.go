package provider

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type serviceDatabase struct{ vmOrderResource }
type ServiceDBInput struct {
	VMOrderModel
	Version types.String `tfsdk:"version"`
	User    types.String `tfsdk:"admin_username"`
	Secret  types.String `tfsdk:"admin_password_wo"`
	Env     types.String `tfsdk:"admin_password_env"`
	Groups  types.Set    `tfsdk:"security_groups"`
}
type mongoModel struct {
	ServiceDBInput
	Delete types.Int64 `tfsdk:"delete_instance_id"`
	CIDRs  types.Set   `tfsdk:"allowed_cidrs"`
}
type managedDBModel struct {
	ServiceDBInput
	Engine  types.String `tfsdk:"engine"`
	Nodes   types.Int64  `tfsdk:"node_count"`
	App     types.Int64  `tfsdk:"app_id"`
	Members types.List   `tfsdk:"instance_ids"`
}

func (m *mongoModel) deleteTarget() types.Int64   { return m.Delete }
func (*managedDBModel) deleteTarget() types.Int64 { return types.Int64Null() }
func NewMongoOrderResource() resource.Resource {
	return &serviceDatabase{vmOrderResource{code: client.MongoCode, label: "MongoDB", passwordAttr: "admin_password_wo", newModel: func() vmOrderModel { return &mongoModel{} }}}
}
func NewManagedDatabaseOrderResource() resource.Resource {
	return &serviceDatabase{vmOrderResource{code: client.ManagedDBCode, label: "Managed database", passwordAttr: "admin_password_wo", newModel: func() vmOrderModel { return &managedDBModel{} }}}
}
func (r *serviceDatabase) Metadata(_ context.Context, q resource.MetadataRequest, o *resource.MetadataResponse) {
	o.TypeName = q.ProviderTypeName + "_mongodb_order"
	if r.code == client.ManagedDBCode {
		o.TypeName = q.ProviderTypeName + "_managed_database_order"
	}
}
func dbEnv(managed bool) string {
	if managed {
		return "MTN_CLOUD_MANAGED_DATABASE_PASSWORD"
	}
	return "MTN_CLOUD_MONGODB_PASSWORD"
}
func (r *serviceDatabase) Schema(_ context.Context, _ resource.SchemaRequest, o *resource.SchemaResponse) {
	a := vmOrderAttributes(r.code)
	managed := r.code == client.ManagedDBCode
	env := dbEnv(managed)
	a["version"] = schema.StringAttribute{Required: true, Description: "Exact catalog version label or value for this engine."}
	a["admin_username"] = schema.StringAttribute{Required: true, Description: "Administrator login."}
	a["admin_password_wo"] = orderPasswordAttribute("admin_password_env")
	a["admin_password_env"] = schema.StringAttribute{Optional: true, Description: "Runner variable containing the creation password. Defaults to " + env + ".", Validators: []validator.String{stringvalidator.RegexMatches(regexp.MustCompile("^"+env+"(_[A-Z0-9_]+)?$"), "use "+env+" or a suffixed variant")}}
	a["security_groups"] = schema.SetAttribute{Optional: !managed, Required: managed, ElementType: types.StringType, Validators: []validator.Set{setvalidator.SizeAtLeast(1)}, Description: "Additional project security groups. The project default remains attached."}
	desc := "Preview a billable standalone MongoDB order with authentication and TLS required. Inputs are immutable. Destroy requires explicit retention or a confirmed original VM ID. Back up before enabling deletion."
	if managed {
		delete(a, "delete_instance_id")
		a["engine"] = schema.StringAttribute{Required: true, Validators: []validator.String{stringvalidator.OneOf("mysql", "postgres")}}
		a["node_count"] = schema.Int64Attribute{Required: true, Validators: []validator.Int64{int64validator.OneOf(1, 3)}, Description: "Expected database VM count. MTN does not support two nodes."}
		a["app_id"] = schema.Int64Attribute{Computed: true, Description: "Application linked to the inventory execution."}
		a["instance_ids"] = schema.ListAttribute{Computed: true, ElementType: types.Int64Type, Description: "Verified initial member IDs in ascending order. Membership drift is reported."}
		for _, k := range []string{"instance_id", "creation_instance_id"} {
			a[k] = schema.Int64Attribute{Computed: true, Description: "Reserved for single-VM orders. Always null for applications."}
		}
		a["creation_execution_id"] = schema.Int64Attribute{Computed: true, Description: "Pinned application execution."}
		desc = "Preview a billable managed database application. Inputs are immutable. Verify application membership and database access separately. Destroy with allow_forget only removes tracking. Remove the application and its billable dependencies separately."
	} else {
		a["allowed_cidrs"] = schema.SetAttribute{Required: true, ElementType: types.StringType, Validators: []validator.Set{setvalidator.SizeAtLeast(1)}, Description: "Explicit IPv4 client prefixes. The unrestricted /0 is refused."}
	}
	o.Schema = schema.Schema{Description: desc, Attributes: a}
}
func (m *ServiceDBInput) values(ctx context.Context, group, password string, managed bool) (client.CatalogVMInput, string, error) {
	in := client.CatalogVMInput{Group: group, ResourcePool: m.Pool.ValueString(), Name: m.Name.ValueString(), Plan: m.Plan.ValueString(), Version: m.Version.ValueString(), CloudID: m.Cloud.ValueInt64(), NetworkID: m.Network.ValueInt64(), RootVolumeSize: m.Disk.ValueInt64()}
	if !m.Groups.IsNull() && m.Groups.ElementsAs(ctx, &in.SecurityGroups, false).HasError() {
		return in, "", fmt.Errorf("invalid security groups")
	}
	if password == "" {
		env := firstNonEmpty(m.Env.ValueString(), dbEnv(managed))
		password = os.Getenv(env)
		if password == "" {
			return in, "", fmt.Errorf("set %s or provide admin_password_wo", env)
		}
	}
	return in, password, nil
}
func (m *mongoModel) request(ctx context.Context, c *client.Client, group, password string) (client.CatalogOrderRequest, error) {
	in, secret, err := m.values(ctx, group, password, false)
	if err != nil {
		return client.CatalogOrderRequest{}, err
	}
	var prefixes []string
	if m.CIDRs.ElementsAs(ctx, &prefixes, false).HasError() {
		return client.CatalogOrderRequest{}, fmt.Errorf("invalid allowed_cidrs")
	}
	return c.MongoOrder(ctx, in, m.User.ValueString(), secret, prefixes)
}
func (m *managedDBModel) request(ctx context.Context, c *client.Client, group, password string) (client.CatalogOrderRequest, error) {
	in, secret, err := m.values(ctx, group, password, true)
	if err != nil {
		return client.CatalogOrderRequest{}, err
	}
	return c.ManagedDatabaseOrder(ctx, in, m.Engine.ValueString(), m.User.ValueString(), secret, m.Nodes.ValueInt64())
}

// A workflow can finish before its application is visible. Preserve the
// receipt, pin the first confirmed identity and never infer ownership by name.
func (m *managedDBModel) delivery(ctx context.Context, c *client.Client, item *client.CatalogOrder, wait bool) error {
	m.Provisioning = types.StringValue("unverified")
	if err := c.CatalogOrderFailure(ctx, item); err != nil {
		m.Provisioning = types.StringValue("failed")
		return err
	}
	ref := client.AppReference{OrderID: item.ID, ExecutionID: m.Receipt.ValueInt64(), ID: m.App.ValueInt64(), NetworkID: m.Network.ValueInt64()}
	if !m.Members.IsNull() && m.Members.ElementsAs(ctx, &ref.ExpectedIDs, false).HasError() {
		return fmt.Errorf("invalid expected membership")
	}
	for {
		app, err := c.ObserveApp(ctx, ref)
		if wait && client.IsNotFound(err) {
			select {
			case <-ctx.Done():
				return fmt.Errorf("application unavailable before timeout. Inspect inventory before retrying")
			case <-time.After(10 * time.Second):
				continue
			}
		}
		if err != nil {
			return fmt.Errorf("cannot verify application link for order %d. Inspect inventory before retrying", item.ID)
		}
		if !m.Name.IsNull() && app.Name != m.Name.ValueString() {
			return fmt.Errorf("application name mismatch")
		}
		ref.ID, ref.ExecutionID = app.ID, app.ExecutionID
		m.App, m.Receipt = types.Int64Value(app.ID), types.Int64Value(app.ExecutionID)
		status := app.Delivery
		if status == "running" && !m.Nodes.IsNull() && int64(len(app.Members)) != m.Nodes.ValueInt64() {
			status = "pending"
		}
		m.Provisioning = types.StringValue(status)
		if status == "running" {
			ids := make([]int64, len(app.Members))
			for i, v := range app.Members {
				ids[i] = v.ID
			}
			var diags diag.Diagnostics
			m.Members, diags = types.ListValueFrom(ctx, types.Int64Type, ids)
			if diags.HasError() {
				return fmt.Errorf("cannot record membership")
			}
			return nil
		}
		if !wait || status != "pending" {
			return fmt.Errorf("application delivery %s, verify member placement, count and health", status)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("application not confirmed before timeout. Inspect inventory before retrying")
		case <-time.After(10 * time.Second):
		}
	}
}
