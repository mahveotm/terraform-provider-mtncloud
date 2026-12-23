package provider

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

// CatalogOrderModel holds the immutable receipt and shared placement inputs.
// Only workflows with a VM verification contract expose instance identities.
type CatalogOrderModel struct {
	ID           types.String `tfsdk:"id"`
	Product      types.Int64  `tfsdk:"catalog_item_id"`
	Status       types.String `tfsdk:"order_status"`
	Execution    types.String `tfsdk:"execution_status"`
	Provisioning types.String `tfsdk:"provisioning_status"`
	Name         types.String `tfsdk:"name"`
	Group        types.String `tfsdk:"group"`
	Pool         types.String `tfsdk:"resource_pool"`
	Cloud        types.Int64  `tfsdk:"cloud_id"`
	Network      types.Int64  `tfsdk:"network_id"`
	Plan         types.String `tfsdk:"plan"`
	Disk         types.Int64  `tfsdk:"root_volume_size_gb"`

	Receipt types.Int64 `tfsdk:"creation_execution_id"`

	Forget types.Bool `tfsdk:"allow_forget"`
}

// ReceiptOrderModel tracks workflows without verified infrastructure ownership.
type ReceiptOrderModel struct{ CatalogOrderModel }

func (*ReceiptOrderModel) vm() *VMOrderModel         { return nil }
func (*ReceiptOrderModel) deleteTarget() types.Int64 { return types.Int64Null() }

type VMOrderModel struct {
	CatalogOrderModel
	Original types.Int64 `tfsdk:"creation_instance_id"`
	VM       types.Int64 `tfsdk:"instance_id"`
}

func (m *CatalogOrderModel) base() *CatalogOrderModel { return m }
func (m *VMOrderModel) vm() *VMOrderModel             { return m }

type vmOrderModel interface {
	// Every product must explicitly opt into guarded VM removal or return null.
	deleteTarget() types.Int64
	base() *CatalogOrderModel
	vm() *VMOrderModel
	request(ctx context.Context, c *client.Client, group, password string) (client.CatalogOrderRequest, error)
}

// All orders track an inventory receipt. Only eligible standalone orders
// can authorize VM deletion with a separately confirmed creation ID.
type vmOrderResource struct {
	provisioningBase
	label, code, passwordAttr string
	newModel                  func() vmOrderModel
}

func vmOrderAttributes(code string) map[string]schema.Attribute {
	positive := []validator.Int64{int64validator.AtLeast(1)}
	return map[string]schema.Attribute{
		"id":                    computedIDAttribute("Catalog inventory item ID, distinct from the product ID."),
		"catalog_item_id":       schema.Int64Attribute{Computed: true, Description: "Product ID resolved from " + code + "."},
		"order_status":          schema.StringAttribute{Computed: true, Description: "Inventory status. ORDERED alone does not indicate completion."},
		"execution_status":      schema.StringAttribute{Computed: true, Description: "Raw MTN workflow status. A successful workflow can contain a rejected request."},
		"provisioning_status":   schema.StringAttribute{Computed: true, Description: "Provider verification result (`pending`, `failed`, `unverified` or `running`). A `running` result confirms a linked VM. Verify service connectivity separately."},
		"name":                  schema.StringAttribute{Required: true, Description: "Service name submitted to MTN."},
		"group":                 schema.StringAttribute{Optional: true, Description: "Placement group name. Defaults to the provider group."},
		"resource_pool":         schema.StringAttribute{Required: true, Description: "Project name, ID or pool code."},
		"cloud_id":              schema.Int64Attribute{Optional: true, Validators: positive, Description: "Cloud ID when placement is ambiguous."},
		"network_id":            schema.Int64Attribute{Required: true, Validators: positive, Description: "Primary private network in this project."},
		"plan":                  schema.StringAttribute{Required: true, Description: "Exact plan label or value from the project's catalog choices."},
		"root_volume_size_gb":   schema.Int64Attribute{Required: true, Validators: positive, Description: "Root volume size in GiB."},
		"instance_id":           schema.Int64Attribute{Computed: true, Description: "VM verified running at creation or refresh. Null if unverified."},
		"creation_instance_id":  schema.Int64Attribute{Computed: true, Description: "VM pinned at verified creation with a structured execution link."},
		"creation_execution_id": schema.Int64Attribute{Computed: true, Description: "Workflow pinned at verified creation. Imported and legacy orders cannot authorize VM deletion."},
		"delete_instance_id":    schema.Int64Attribute{Optional: true, Validators: positive, Description: "Apply the verified `creation_instance_id` separately to authorize permanent VM and disk deletion on destroy. MTN Cloud retains the receipt. Conflicts with `allow_forget = true`."},
		"allow_forget":          schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Defaults to `false`. Set to `true` in a separate apply before destroying the Terraform resource to stop tracking the order. The service remains billable."},
	}
}

func receiptOrderAttributes(code string) map[string]schema.Attribute {
	a := vmOrderAttributes(code)
	for _, key := range []string{"instance_id", "creation_instance_id", "delete_instance_id"} {
		delete(a, key)
	}
	a["creation_execution_id"] = schema.Int64Attribute{Computed: true, Description: "Workflow ID observed at creation, when available. Imported receipts have no creation evidence."}
	a["provisioning_status"] = schema.StringAttribute{Computed: true, Description: "Receipt assessment. Pending while waiting for execution, failed on a confirmed rejection, otherwise unverified. Workflow completion cannot establish service readiness."}
	return a
}

func orderPasswordAttribute(env string) schema.StringAttribute {
	return schema.StringAttribute{
		Optional: true, Sensitive: true, WriteOnly: true,
		Validators:  []validator.String{stringvalidator.ConflictsWith(path.MatchRoot(env))},
		Description: "Creation-only password for Terraform 1.11+. Conflicts with " + env + ". Use an ephemeral variable. Terraform omits this argument from plan and state. Changes do not rotate credentials.",
	}
}

// Read write-only inputs directly from configuration. Never copy them into
// a model that might be persisted, even on partial creation or recovery.
func (r *vmOrderResource) password(ctx context.Context, config tfsdk.Config, d *diag.Diagnostics) types.String {
	if r.passwordAttr == "" {
		return types.StringNull()
	}
	var value types.String
	d.Append(config.GetAttribute(ctx, path.Root(r.passwordAttr), &value)...)
	if !value.IsUnknown() && !value.IsNull() && strings.TrimSpace(value.ValueString()) == "" {
		d.AddAttributeError(path.Root(r.passwordAttr), "Empty password", "Provide a non-blank password or omit this argument to use the runner environment.")
	}
	return value
}

func (r *vmOrderResource) prepare(ctx context.Context, m vmOrderModel, password string) (client.CatalogOrderRequest, error) {
	if !m.deleteTarget().IsNull() {
		return client.CatalogOrderRequest{}, fmt.Errorf("delete_instance_id cannot be set at creation")
	}
	if m.base().Forget.ValueBool() {
		return client.CatalogOrderRequest{}, fmt.Errorf("allow_forget must be false during creation. Enable it only in a separate apply")
	}
	return m.request(ctx, r.client, firstNonEmpty(m.base().Group.ValueString(), r.defaults.Group), password)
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
		case "cluster_id", "cluster_uuid", "initial_node_roles", "app_id", "instance_ids", "id", "catalog_item_id", "order_status", "execution_status", "provisioning_status", "instance_id", "creation_execution_id", "creation_instance_id", "delete_instance_id", "allow_forget":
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

func (r *vmOrderResource) checkForget(model vmOrderModel, d *diag.Diagnostics) {
	m, target := model.base(), model.deleteTarget()
	if !target.IsNull() {
		if m.Forget.ValueBool() || m.Receipt.ValueInt64() <= 0 || model.vm() == nil || !model.vm().Original.Equal(target) || target.ValueInt64() <= 0 {
			d.AddError("Unsafe VM deletion", "Use a verified creation receipt and disable allow_forget.")
			return
		}
		d.AddWarning("Permanent VM deletion", fmt.Sprintf("Destroy will remove VM %d and its disks. The inventory receipt remains.", target.ValueInt64()))
		return
	}
	if !m.Forget.ValueBool() || m.ID.ValueString() == unknownVMOrder {
		d.AddError(r.label+" order protected", "Verify the order in Catalog > Inventory. To forget a tracked order, set allow_forget = true and apply before removal. Forgetting leaves the service running and billable.")
		return
	}
	d.AddWarning(r.label+" retained", "Only Terraform tracking will be removed. Delete the service separately in MTN Cloud to stop billing.")
}

// Check at both plan and create, even when order inputs are deferred.
// Neither project plan choices nor account budgets establish a quote.
func (r *vmOrderResource) checkCatalogPrice(d *diag.Diagnostics) {
	const detail = "The provider cannot verify the order price or remaining spending allowance. Check the service price and applicable price policy with MTN before ordering."
	if r.defaults != nil && r.defaults.RequireVerifiedCatalogPrice {
		d.AddError(r.label+" order blocked by require_verified_catalog_price", detail)
		return
	}
	d.AddWarning(r.label+" order price unknown", detail+" Applying may incur charges.")
}

func (r *vmOrderResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if r.checkSpendingPlan(ctx, req, resp) {
		return
	}
	d := &resp.Diagnostics
	model := r.newModel()
	if req.Plan.Raw.IsNull() {
		d.Append(req.State.Get(ctx, model)...)
		if !d.HasError() {
			r.checkForget(model, d)
		}
		return
	}
	if req.State.Raw.IsNull() {
		r.checkCatalogPrice(d)
		if d.HasError() {
			return
		}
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
	password := r.password(ctx, req.Config, d)
	if d.HasError() || password.IsUnknown() {
		return
	}
	order, err := r.prepare(ctx, model, password.ValueString())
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
	if r.spendingBlocked(ctx, &resp.Diagnostics) {
		return
	}
	model := r.newModel()
	m := model.base()
	d := &resp.Diagnostics
	r.checkCatalogPrice(d)
	if d.HasError() {
		return
	}
	d.Append(req.Plan.Get(ctx, model)...)
	if d.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	password := r.password(ctx, req.Config, d)
	if password.IsUnknown() {
		d.AddError("Unknown order password", "Resolve the write-only password before applying.")
	}
	if d.HasError() {
		return
	}
	order, err := r.prepare(ctx, model, password.ValueString())
	if err != nil {
		opError(d, "Prepare", r.label+" Order", err)
		return
	}
	id, err := r.client.SubmitCatalogOrder(ctx, order)
	if err != nil && !errors.Is(err, client.ErrCatalogOutcomeUnknown) {
		opError(d, "Submit", r.label+" Order", err)
		return
	}
	if db, ok := model.(*managedDBModel); ok {
		db.App = types.Int64Null()
		db.Members = types.ListNull(types.Int64Type)
	}
	if k, ok := model.(*kubeModel); ok {
		k.Cluster = types.Int64Null()
		k.UUID = types.StringNull()
		k.Roles = types.MapNull(types.StringType)
	}
	m.Product = types.Int64Value(order.ProductID)
	m.Status, m.Execution = types.StringNull(), types.StringNull()
	m.Receipt = types.Int64Null()
	vm := model.vm()
	if vm != nil {
		vm.VM, vm.Original = types.Int64Null(), types.Int64Null()
	}
	m.Provisioning = types.StringValue("unverified")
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
	if k, ok := model.(*kubeModel); ok {
		item, result, err := r.client.WaitForKubernetes(ctx, id, k.expectation(r.defaults.Group, nil))
		if item != nil && r.observe(m, item, d) {
			k.recordDelivery(context.WithoutCancel(ctx), result, d)
			d.Append(resp.State.Set(context.WithoutCancel(ctx), model)...)
		}
		if err != nil {
			if result.Status == "unverified" && item != nil && result.ClusterID > 0 {
				d.AddWarning("Check Kubernetes delivery", err.Error())
			} else {
				opError(d, "Confirm", r.label, err)
			}
		}
		return
	}
	if vm == nil {
		item, status, err := r.client.WaitForCatalogReceipt(ctx, id)
		if item != nil && r.observe(m, item, d) {
			m.Provisioning = types.StringValue(status)
			if item.Execution != nil && item.Execution.ID != nil && *item.Execution.ID > 0 {
				m.Receipt = types.Int64Value(*item.Execution.ID)
			}
			d.Append(resp.State.Set(context.WithoutCancel(ctx), model)...)
		}
		if err != nil {
			opError(d, "Confirm", r.label+" Order", err)
		}
		return
	}
	if db, ok := model.(*managedDBModel); ok {
		want := db.expectation()
		want.OrderID = id
		item, app, err := r.client.WaitForCatalogApp(ctx, want)
		if item != nil && r.observe(m, item, d) {
			db.recordDelivery(context.WithoutCancel(ctx), app, d)
			d.Append(resp.State.Set(context.WithoutCancel(ctx), model)...)
		}
		if err != nil {
			opError(d, "Confirm", r.label, err)
		}
		return
	}
	item, result := r.client.WaitForCatalogVM(ctx, id, m.Name.ValueString(), m.Network.ValueInt64())
	m.Provisioning = types.StringValue(result.Status)
	if result.InstanceID > 0 {
		vm.VM = types.Int64Value(result.InstanceID)
		if result.Owned {
			vm.Original = vm.VM
			m.Receipt = types.Int64Value(*item.Execution.ID)
		}
	}
	if item != nil && r.observe(m, item, d) {
		d.Append(resp.State.Set(context.WithoutCancel(ctx), model)...)
	}
	if result.Issue != nil {
		opError(d, "Confirm", r.label+" Order", result.Issue)
	}
}

func (r *vmOrderResource) observe(m *CatalogOrderModel, item *client.CatalogOrder, d *diag.Diagnostics) bool {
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
func (r *vmOrderResource) verify(ctx context.Context, model vmOrderModel, item *client.CatalogOrder, d *diag.Diagnostics) {
	if k, ok := model.(*kubeModel); ok {
		var roles map[string]string
		if !k.Roles.IsNull() {
			d.Append(k.Roles.ElementsAs(ctx, &roles, false)...)
			if d.HasError() {
				return
			}
		}
		delivery, e := r.client.VerifyKubernetes(ctx, k.expectation(r.defaults.Group, roles), item)
		k.recordDelivery(ctx, delivery, d)
		if e != nil {
			d.AddWarning("Check Kubernetes delivery", e.Error())
		}
		return
	}
	if db, ok := model.(*managedDBModel); ok {
		want := db.expectation()
		want.OrderID = item.ID
		if !db.Members.IsNull() {
			d.Append(db.Members.ElementsAs(ctx, &want.ExpectedIDs, false)...)
			if d.HasError() {
				return
			}
		}
		app, err := r.client.VerifyCatalogApp(ctx, want, item)
		db.recordDelivery(ctx, app, d)
		if err != nil {
			d.AddWarning("Check managed database delivery", err.Error())
		}
		return
	}
	m := model.base()
	vm := model.vm()
	if vm == nil {
		if !m.Receipt.IsNull() && (item.Execution == nil || item.Execution.ID == nil || *item.Execution.ID != m.Receipt.ValueInt64()) {
			d.AddError("Unverified "+r.label+" execution", "The original workflow link is missing or changed. Check Catalog > Inventory before retrying.")
			return
		}
		status, err := r.client.VerifyCatalogReceipt(ctx, item)
		m.Provisioning = types.StringValue(status)
		if err != nil {
			d.AddWarning(r.label+" order "+status, err.Error())
		}
		return
	}
	result := r.client.VerifyCatalogVM(ctx, item, m.Name.ValueString(), m.Network.ValueInt64())
	vm.VM = types.Int64Null()
	if result.InstanceID > 0 {
		vm.VM = types.Int64Value(result.InstanceID)
	}
	m.Provisioning = types.StringValue(result.Status)
	if result.Issue != nil {
		d.AddWarning(r.label+" order "+result.Status, result.Issue.Error()+" Terraform is tracking the order. Refreshing it does not provision the service.")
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
		r.verify(ctx, model, item, d)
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
	if k, ok := model.(*kubeModel); ok {
		prior := old.(*kubeModel)
		k.Cluster, k.UUID, k.Roles = prior.Cluster, prior.UUID, prior.Roles
	}
	m, prior := model.base(), old.base()
	m.ID, m.Product, m.Status, m.Execution = prior.ID, prior.Product, prior.Status, prior.Execution
	m.Provisioning = prior.Provisioning
	if db, ok := model.(*managedDBModel); ok {
		original := old.(*managedDBModel)
		db.App, db.Members = original.App, original.Members
	}
	m.Receipt = prior.Receipt
	if vm := model.vm(); vm != nil {
		vm.Original, vm.VM = old.vm().Original, old.vm().VM
	}
	target := model.deleteTarget()
	if !target.IsNull() && (m.Forget.ValueBool() || m.Receipt.ValueInt64() <= 0 || model.vm() == nil || !model.vm().Original.Equal(target) || target.ValueInt64() != model.vm().VM.ValueInt64()) {
		d.AddError("Unsafe VM deletion", "Confirm the running instance_id from a verified creation and disable allow_forget.")
		return
	}
	d.Append(resp.State.Set(ctx, model)...)
}

func (r *vmOrderResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	model := r.newModel()
	m := model.base()
	resp.Diagnostics.Append(req.State.Get(ctx, model)...)
	if !resp.Diagnostics.HasError() {
		r.checkForget(model, &resp.Diagnostics)
		target := model.deleteTarget()
		if resp.Diagnostics.HasError() || target.IsNull() {
			return
		}
		id, ok := parseID(m.ID, r.label, &resp.Diagnostics)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		defer cancel()
		item, err := r.client.GetCatalogOrder(ctx, id)
		if err != nil {
			opError(&resp.Diagnostics, "Verify", r.label, err)
			return
		}
		if !r.observe(m, item, &resp.Diagnostics) {
			return
		}
		if err := r.client.DeleteCatalogVM(ctx, item, m.Receipt.ValueInt64(), target.ValueInt64(), m.Name.ValueString(), m.Network.ValueInt64()); err != nil {
			opError(&resp.Diagnostics, "Remove", r.label, err)
		}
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
	product, err := r.client.CatalogOrderProduct(ctx, r.code)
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
	*m = CatalogOrderModel{ID: types.StringValue(strconv.FormatInt(id, 10)), Product: types.Int64Value(product.ID), Forget: types.BoolValue(false)}
	if r.observe(m, item, d) {
		r.verify(ctx, model, item, d)
		d.Append(resp.State.Set(ctx, model)...)
	}
}
