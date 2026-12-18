package provider

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

// VMOrderModel contains only order metadata and placement shared by the two
// standalone VM workflows. Product-specific inputs stay in their own models.
type VMOrderModel struct {
	ID        types.String `tfsdk:"id"`
	Product   types.Int64  `tfsdk:"catalog_item_id"`
	Status    types.String `tfsdk:"order_status"`
	Execution types.String `tfsdk:"execution_status"`
	Name      types.String `tfsdk:"name"`
	Group     types.String `tfsdk:"group"`
	Pool      types.String `tfsdk:"resource_pool"`
	Cloud     types.Int64  `tfsdk:"cloud_id"`
	Network   types.Int64  `tfsdk:"network_id"`
	Plan      types.String `tfsdk:"plan"`
	Disk      types.Int64  `tfsdk:"root_volume_size_gb"`
	Forget    types.Bool   `tfsdk:"allow_forget"`
}

func (m *VMOrderModel) base() *VMOrderModel { return m }

type vmOrderModel interface {
	base() *VMOrderModel
	request(context.Context, *client.Client, string) (client.CatalogOrderRequest, error)
}

// This lifecycle owns an immutable inventory receipt, never the VM or disks.
type vmOrderResource struct {
	resourceBase
	label, code string
	newModel    func() vmOrderModel
}

func vmOrderAttributes(code string) map[string]schema.Attribute {
	positive := []validator.Int64{int64validator.AtLeast(1)}
	return map[string]schema.Attribute{
		"id":                  computedIDAttribute("Catalog inventory item ID, distinct from the product ID."),
		"catalog_item_id":     schema.Int64Attribute{Computed: true, Description: "Product ID resolved from " + code + "."},
		"order_status":        schema.StringAttribute{Computed: true, Description: "Inventory status. ORDERED alone does not indicate completion."},
		"execution_status":    schema.StringAttribute{Computed: true, Description: "Workflow status when exposed by MTN."},
		"name":                schema.StringAttribute{Required: true, Description: "Service name submitted to MTN."},
		"group":               schema.StringAttribute{Optional: true, Description: "Placement group name. Defaults to the provider group."},
		"resource_pool":       schema.StringAttribute{Required: true, Description: "Project name, ID or pool code."},
		"cloud_id":            schema.Int64Attribute{Optional: true, Validators: positive, Description: "Cloud ID when placement is ambiguous."},
		"network_id":          schema.Int64Attribute{Required: true, Validators: positive, Description: "Primary private network in this project."},
		"plan":                schema.StringAttribute{Required: true, Description: "Exact plan label or value from the project's catalog choices."},
		"root_volume_size_gb": schema.Int64Attribute{Required: true, Validators: positive, Description: "Root volume size in GiB."},
		"allow_forget":        schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Set true in a separate apply before removing the order from state. Does not delete the service or stop billing."},
	}
}

func (r *vmOrderResource) prepare(ctx context.Context, m vmOrderModel) (client.CatalogOrderRequest, error) {
	if m.base().Forget.ValueBool() {
		return client.CatalogOrderRequest{}, fmt.Errorf("allow_forget must be false during creation. Enable it only in a separate apply")
	}
	return m.request(ctx, r.client, firstNonEmpty(m.base().Group.ValueString(), r.defaults.Group))
}

// Use Terraform's equality for input sets. Computed observations and the
// local retention switch are the only fields that can change after adoption.
func (r *vmOrderResource) checkInputs(old, plan tftypes.Value, d *diag.Diagnostics) bool {
	var before, after map[string]tftypes.Value
	if err := plan.As(&after); err != nil {
		opError(d, "Decode", r.label, err)
		return false
	}
	if !old.IsNull() {
		if err := old.As(&before); err != nil {
			opError(d, "Decode", r.label, err)
			return false
		}
		if before["name"].IsNull() {
			d.AddWarning("Adopting imported order inputs", "MTN does not expose the original form. Verify the supplied settings against the order. Terraform records them locally without submitting an order.")
			return true
		}
	}
	known := true
	for key, v := range after {
		switch key {
		case "id", "catalog_item_id", "order_status", "execution_status", "allow_forget":
			continue
		}
		if !v.IsFullyKnown() {
			known = false
			continue
		}
		if before != nil && !before[key].Equal(v) {
			d.AddError("Immutable "+r.label+" order", fmt.Sprintf("Changing %s would require a new billable order. The provider will not replace this order automatically.", key))
			return false
		}
	}
	return known
}

func (r *vmOrderResource) checkForget(m *VMOrderModel, d *diag.Diagnostics) {
	if !m.Forget.ValueBool() || m.ID.ValueString() == unknownVMOrder {
		d.AddError(r.label+" order protected", "Verify the order in Catalog > Inventory. To forget a tracked order, set allow_forget = true and apply before removal. Forgetting leaves the service running and billable.")
		return
	}
	d.AddWarning(r.label+" retained", "Only Terraform tracking will be removed. Delete the service separately in MTN Cloud to stop billing.")
}

func (r *vmOrderResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	d := &resp.Diagnostics
	model := r.newModel()
	if req.Plan.Raw.IsNull() {
		d.Append(req.State.Get(ctx, model)...)
		if !d.HasError() {
			r.checkForget(model.base(), d)
		}
		return
	}
	if !r.checkInputs(req.State.Raw, req.Plan.Raw, d) || !req.State.Raw.IsNull() {
		return
	}
	d.Append(req.Plan.Get(ctx, model)...)
	if d.HasError() {
		return
	}
	if r.client == nil {
		return
	}
	order, err := r.prepare(ctx, model)
	if err == nil {
		err = r.client.ValidateCatalogOrder(ctx, order)
	}
	if err != nil {
		opError(d, "Validate", r.label+" Order", err)
	}
}

// Preserve a state binding even when MTN may have accepted a POST without
// returning a usable receipt. Never guess an inventory ID from a name.
const unknownVMOrder = "unconfirmed"

func (r *vmOrderResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	model := r.newModel()
	m := model.base()
	d := &resp.Diagnostics
	d.Append(req.Plan.Get(ctx, model)...)
	if d.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	order, err := r.prepare(ctx, model)
	if err != nil {
		opError(d, "Prepare", r.label+" Order", err)
		return
	}
	id, err := r.client.SubmitCatalogOrder(ctx, order)
	if err != nil && !errors.Is(err, client.ErrCatalogOutcomeUnknown) {
		opError(d, "Submit", r.label+" Order", err)
		return
	}
	m.Product = types.Int64Value(order.ProductID)
	m.Status, m.Execution = types.StringNull(), types.StringNull()
	m.ID = types.StringValue(unknownVMOrder)
	if id > 0 {
		m.ID = types.StringValue(strconv.FormatInt(id, 10))
	}
	d.Append(resp.State.Set(context.WithoutCancel(ctx), model)...)
	if err != nil {
		opError(d, "Submit", r.label+" Order", err)
		return
	}
	if d.HasError() {
		return
	}
	item, err := r.client.WaitForCatalogExecution(ctx, id)
	if item != nil && r.observe(m, item, d) {
		d.Append(resp.State.Set(context.WithoutCancel(ctx), model)...)
	}
	if err != nil {
		opError(d, "Confirm", r.label+" Order", err)
	}
}

func (r *vmOrderResource) observe(m *VMOrderModel, item *client.CatalogOrder, d *diag.Diagnostics) bool {
	if item.Type.ID != m.Product.ValueInt64() || (item.Type.Code != "" && item.Type.Code != r.code) {
		d.AddError("Unverified "+r.label+" order", fmt.Sprintf("Inventory item %d does not confirm the expected "+r.label+" product. Check Catalog > Inventory.", item.ID))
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
func (r *vmOrderResource) warnFailure(ctx context.Context, item *client.CatalogOrder, d *diag.Diagnostics) {
	if err := r.client.CatalogOrderFailure(ctx, item); err != nil {
		d.AddWarning(r.label+" order failed", err.Error()+" Terraform is tracking the order. Refreshing it does not provision the service.")
	}
}

func (r *vmOrderResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	model := r.newModel()
	m := model.base()
	d := &resp.Diagnostics
	d.Append(req.State.Get(ctx, model)...)
	if d.HasError() {
		return
	}
	if m.ID.ValueString() == unknownVMOrder {
		d.AddError("Unconfirmed "+r.label+" order", "Check Catalog > Inventory before changing state. Back up state and import the verified order by inventory ID. Do not submit another order while the outcome is uncertain.")
		return
	}
	id, ok := parseID(m.ID, r.label+" order", d)
	if !ok {
		return
	}
	item, err := r.client.GetCatalogOrder(ctx, id)
	if err != nil {
		// Missing order history is not evidence that the service was removed.
		d.AddError("Cannot verify "+r.label+" order", fmt.Sprintf("Inventory item %d could not be read. Check permissions and Catalog > Inventory. Terraform will keep this order in state.", id))
		return
	}
	if r.observe(m, item, d) {
		r.warnFailure(ctx, item, d)
		d.Append(resp.State.Set(ctx, model)...)
	}
}

func (r *vmOrderResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	d := &resp.Diagnostics
	if !r.checkInputs(req.State.Raw, req.Plan.Raw, d) {
		if !d.HasError() {
			d.AddError("Unknown order inputs", "Resolve all order inputs before applying.")
		}
		return
	}
	old, model := r.newModel(), r.newModel()
	d.Append(req.State.Get(ctx, old)...)
	d.Append(req.Plan.Get(ctx, model)...)
	if d.HasError() {
		return
	}
	m, prior := model.base(), old.base()
	m.ID, m.Product, m.Status, m.Execution = prior.ID, prior.Product, prior.Status, prior.Execution
	d.Append(resp.State.Set(ctx, model)...)
}

func (r *vmOrderResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	model := r.newModel()
	m := model.base()
	resp.Diagnostics.Append(req.State.Get(ctx, model)...)
	if !resp.Diagnostics.HasError() {
		r.checkForget(m, &resp.Diagnostics)
	}
}

func (r *vmOrderResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	d := &resp.Diagnostics
	id, ok := parseID(types.StringValue(req.ID), r.label+" order", d)
	if !ok {
		return
	}
	if id <= 0 {
		d.AddError("Invalid "+r.label+" order", "Use a positive inventory item ID.")
		return
	}
	product, err := r.client.CatalogItemBy(ctx, 0, r.code, "")
	if err != nil {
		opError(d, "Resolve", r.label+" Product", err)
		return
	}
	item, err := r.client.GetCatalogOrder(ctx, id)
	if err != nil {
		d.AddError("Cannot import "+r.label+" order", "Check the inventory item ID and your access to Catalog > Inventory.")
		return
	}
	model := r.newModel()
	m := model.base()
	*m = VMOrderModel{ID: types.StringValue(strconv.FormatInt(id, 10)), Product: types.Int64Value(product.ID), Forget: types.BoolValue(false)}
	if r.observe(m, item, d) {
		r.warnFailure(ctx, item, d)
		d.Append(resp.State.Set(ctx, model)...)
	}
}
