package provider

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type boostCacheOrderResource struct{ resourceBase }
type boostCacheModel struct {
	ID          types.String `tfsdk:"id"`
	Product     types.Int64  `tfsdk:"catalog_item_id"`
	Status      types.String `tfsdk:"order_status"`
	Execution   types.String `tfsdk:"execution_status"`
	Name        types.String `tfsdk:"name"`
	Group       types.String `tfsdk:"group"`
	Pool        types.String `tfsdk:"resource_pool"`
	Cloud       types.Int64  `tfsdk:"cloud_id"`
	Network     types.Int64  `tfsdk:"network_id"`
	Plan        types.String `tfsdk:"plan"`
	Disk        types.Int64  `tfsdk:"root_volume_size_gb"`
	Version     types.String `tfsdk:"valkey_version"`
	Username    types.String `tfsdk:"admin_username"`
	PasswordEnv types.String `tfsdk:"admin_password_env"`
	Forget      types.Bool   `tfsdk:"allow_forget"`
}

func NewBoostCacheOrderResource() resource.Resource { return &boostCacheOrderResource{} }
func (r *boostCacheOrderResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_boost_cache_order"
}

const cachePasswordEnv = "MTN_CLOUD_BOOST_CACHE_PASSWORD"

var cacheEnvPattern = regexp.MustCompile("^" + cachePasswordEnv + "(_[A-Z0-9_]+)?$")

func (r *boostCacheOrderResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	positive := []validator.Int64{int64validator.AtLeast(1)}
	resp.Schema = schema.Schema{Description: "Submits and tracks a billable MTN Boost Cache (Valkey) catalog order. All order inputs are immutable. Workflow success does not verify cache connectivity. Destroy only forgets the order after an explicit opt-in. The service and its charges continue until removed separately in MTN Cloud.", Attributes: map[string]schema.Attribute{
		"id":                  computedIDAttribute("Catalog inventory item ID, distinct from the product ID."),
		"catalog_item_id":     schema.Int64Attribute{Computed: true, Description: "Product ID resolved from Valkey01."},
		"order_status":        schema.StringAttribute{Computed: true, Description: "Inventory status. ORDERED alone does not indicate completion."},
		"execution_status":    schema.StringAttribute{Computed: true, Description: "Workflow status when exposed by MTN."},
		"name":                schema.StringAttribute{Required: true, Description: "Cache name submitted to MTN."},
		"group":               schema.StringAttribute{Optional: true, Description: "Placement group name. Defaults to the provider group."},
		"resource_pool":       schema.StringAttribute{Required: true, Description: "Project name, ID or pool code."},
		"cloud_id":            schema.Int64Attribute{Optional: true, Validators: positive, Description: "Cloud ID when placement is ambiguous."},
		"network_id":          schema.Int64Attribute{Required: true, Validators: positive, Description: "Primary private network in this project."},
		"plan":                schema.StringAttribute{Required: true, Description: "Exact plan label or value from the project's catalog choices."},
		"root_volume_size_gb": schema.Int64Attribute{Required: true, Validators: positive, Description: "Root volume size in GiB."},
		"valkey_version":      schema.StringAttribute{Required: true, Description: "Explicit Valkey version from the live catalog."},
		"admin_username":      schema.StringAttribute{Required: true, Description: "Initial administrator username."},
		"admin_password_env":  schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString(cachePasswordEnv), Validators: []validator.String{stringvalidator.RegexMatches(cacheEnvPattern, "use MTN_CLOUD_BOOST_CACHE_PASSWORD with an optional uppercase underscore suffix")}, Description: "Name of the password environment variable. Defaults to MTN_CLOUD_BOOST_CACHE_PASSWORD. Only the variable name is stored. Changing its contents does not rotate credentials."},
		"allow_forget":        schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Set true in a separate apply before removing the order from state. Does not delete the cache or stop billing."},
	}}
}

func (m boostCacheModel) known() bool {
	return !m.Name.IsUnknown() && !m.Group.IsUnknown() && !m.Pool.IsUnknown() &&
		!m.Cloud.IsUnknown() && !m.Network.IsUnknown() && !m.Plan.IsUnknown() &&
		!m.Disk.IsUnknown() && !m.Version.IsUnknown() && !m.Username.IsUnknown() && !m.PasswordEnv.IsUnknown()
}

func (m boostCacheModel) inputs() client.BoostCacheInput {
	return client.BoostCacheInput{
		Name: m.Name.ValueString(), Group: m.Group.ValueString(), ResourcePool: m.Pool.ValueString(),
		CloudID: m.Cloud.ValueInt64(), NetworkID: m.Network.ValueInt64(),
		Plan: m.Plan.ValueString(), RootVolumeSize: m.Disk.ValueInt64(),
		ValkeyVersion: m.Version.ValueString(), AdminUsername: m.Username.ValueString(),
	}
}

func (r *boostCacheOrderResource) prepare(ctx context.Context, m boostCacheModel) (client.CatalogOrderRequest, error) {
	var empty client.CatalogOrderRequest
	if m.Forget.ValueBool() {
		return empty, fmt.Errorf("allow_forget must be false during creation. Enable it only in a separate apply")
	}
	env := m.PasswordEnv.ValueString()
	password := os.Getenv(env)
	if !cacheEnvPattern.MatchString(env) || password == "" {
		return empty, fmt.Errorf("set the Boost Cache password environment variable on the Terraform runner")
	}
	in := m.inputs()
	in.Group = firstNonEmpty(in.Group, r.defaults.Group)
	in.AdminPassword = password
	return r.client.BoostCacheOrder(ctx, in)
}

func checkCacheUpdate(old, m boostCacheModel, d *diag.Diagnostics) {
	if old.Name.IsNull() {
		d.AddWarning("Adopting imported order inputs", "MTN does not expose the original form. Verify the supplied settings against the order. Terraform records them locally without submitting an order.")
		return
	}
	if old.inputs() != m.inputs() || !old.PasswordEnv.Equal(m.PasswordEnv) {
		d.AddError("Immutable Boost Cache order", "An existing order cannot be edited or automatically replaced. A separate order can incur additional charges.")
	}
}

func checkForget(m boostCacheModel, d *diag.Diagnostics) {
	if !m.Forget.ValueBool() || m.ID.ValueString() == unknownCacheOrder {
		d.AddError("Boost Cache order protected", "Verify the order in Catalog > Inventory. To forget a tracked order, set allow_forget = true and apply before removal. Forgetting leaves the service running and billable.")
		return
	}
	d.AddWarning("Boost Cache retained", "Only Terraform tracking will be removed. Delete the service separately in MTN Cloud to stop billing.")
}

func (r *boostCacheOrderResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	d := &resp.Diagnostics
	var old, m boostCacheModel
	if !req.State.Raw.IsNull() {
		d.Append(req.State.Get(ctx, &old)...)
	}
	if d.HasError() {
		return
	}
	if req.Plan.Raw.IsNull() {
		checkForget(old, d)
		return
	}
	d.Append(req.Plan.Get(ctx, &m)...)
	if d.HasError() || !m.known() {
		return
	}
	if !req.State.Raw.IsNull() {
		checkCacheUpdate(old, m, d)
		return
	}
	if r.client == nil {
		return
	}
	order, err := r.prepare(ctx, m)
	if err == nil {
		err = r.client.ValidateCatalogOrder(ctx, order)
	}
	if err != nil {
		opError(d, "Validate", "Boost Cache Order", err)
	}
}

// Preserve a state binding even when MTN may have accepted a POST without
// returning a usable receipt. Never guess an inventory ID from a name.
const unknownCacheOrder = "unconfirmed"

func (r *boostCacheOrderResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m boostCacheModel
	d := &resp.Diagnostics
	d.Append(req.Plan.Get(ctx, &m)...)
	if d.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	order, err := r.prepare(ctx, m)
	if err != nil {
		opError(d, "Prepare", "Boost Cache Order", err)
		return
	}
	id, err := r.client.SubmitCatalogOrder(ctx, order)
	if err != nil && !errors.Is(err, client.ErrCatalogOutcomeUnknown) {
		opError(d, "Submit", "Boost Cache Order", err)
		return
	}
	m.Product = types.Int64Value(order.ProductID)
	m.Status, m.Execution = types.StringNull(), types.StringNull()
	m.ID = types.StringValue(unknownCacheOrder)
	if id > 0 {
		m.ID = types.StringValue(strconv.FormatInt(id, 10))
	}
	d.Append(resp.State.Set(context.WithoutCancel(ctx), &m)...)
	if err != nil {
		opError(d, "Submit", "Boost Cache Order", err)
		return
	}
	if d.HasError() {
		return
	}
	item, err := r.client.WaitForCatalogExecution(ctx, id)
	if item != nil && m.observe(item, d) {
		d.Append(resp.State.Set(context.WithoutCancel(ctx), &m)...)
	}
	if err != nil {
		opError(d, "Confirm", "Boost Cache Order", err)
	}
}

func (m *boostCacheModel) observe(item *client.CatalogOrder, d *diag.Diagnostics) bool {
	if item.Type.ID != m.Product.ValueInt64() || (item.Type.Code != "" && item.Type.Code != client.BoostCacheCode) {
		d.AddError("Unverified Boost Cache order", fmt.Sprintf("Inventory item %d does not confirm the expected Boost Cache product. Check Catalog > Inventory.", item.ID))
		return false
	}
	m.Status = optionalString(item.Status)
	m.Execution = types.StringNull()
	if item.Execution != nil {
		m.Execution = optionalString(item.Execution.Status)
	}
	return true
}

// A no-change plan describes Terraform state, not service health.
func (r *boostCacheOrderResource) warnFailure(ctx context.Context, item *client.CatalogOrder, d *diag.Diagnostics) {
	if err := r.client.CatalogOrderFailure(ctx, item); err != nil {
		d.AddWarning("Boost Cache order failed", err.Error()+" Terraform is tracking the order. Refreshing it does not provision a cache.")
	}
}

func (r *boostCacheOrderResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m boostCacheModel
	d := &resp.Diagnostics
	d.Append(req.State.Get(ctx, &m)...)
	if d.HasError() {
		return
	}
	if m.ID.ValueString() == unknownCacheOrder {
		d.AddError("Unconfirmed Boost Cache order", "Check Catalog > Inventory before changing state. Back up state and import the verified order by inventory ID. Do not submit another order while the outcome is uncertain.")
		return
	}
	id, ok := parseID(m.ID, "Boost Cache order", d)
	if !ok {
		return
	}
	item, err := r.client.GetCatalogOrder(ctx, id)
	if err != nil {
		// Missing order history is not evidence that the service was removed.
		d.AddError("Cannot verify Boost Cache order", fmt.Sprintf("Inventory item %d could not be read. Check permissions and Catalog > Inventory. Terraform will keep this order in state.", id))
		return
	}
	if m.observe(item, d) {
		r.warnFailure(ctx, item, d)
		d.Append(resp.State.Set(ctx, &m)...)
	}
}

func (r *boostCacheOrderResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var old, m boostCacheModel
	d := &resp.Diagnostics
	d.Append(req.State.Get(ctx, &old)...)
	d.Append(req.Plan.Get(ctx, &m)...)
	if d.HasError() {
		return
	}
	checkCacheUpdate(old, m, d)
	if d.HasError() {
		return
	}
	m.ID, m.Product, m.Status, m.Execution = old.ID, old.Product, old.Status, old.Execution
	d.Append(resp.State.Set(ctx, &m)...)
}

func (r *boostCacheOrderResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m boostCacheModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if !resp.Diagnostics.HasError() {
		checkForget(m, &resp.Diagnostics)
	}
}

func (r *boostCacheOrderResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	d := &resp.Diagnostics
	id, ok := parseID(types.StringValue(req.ID), "Boost Cache order", d)
	if !ok {
		return
	}
	if id <= 0 {
		d.AddError("Invalid Boost Cache order", "Use a positive inventory item ID.")
		return
	}
	product, err := r.client.CatalogItemBy(ctx, 0, client.BoostCacheCode, "")
	if err != nil {
		opError(d, "Resolve", "Boost Cache Product", err)
		return
	}
	item, err := r.client.GetCatalogOrder(ctx, id)
	if err != nil {
		d.AddError("Cannot import Boost Cache order", "Check the inventory item ID and your access to Catalog > Inventory.")
		return
	}
	m := boostCacheModel{ID: types.StringValue(strconv.FormatInt(id, 10)), Product: types.Int64Value(product.ID), Forget: types.BoolValue(false)}
	if m.observe(item, d) {
		r.warnFailure(ctx, item, d)
		d.Append(resp.State.Set(ctx, &m)...)
	}
}
