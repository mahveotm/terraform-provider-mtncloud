package provider

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type networkPeeringResource struct{ resourceBase }
type peeringModel struct {
	ID      types.String `tfsdk:"id"`
	Name    types.String `tfsdk:"name"`
	Routers types.Set    `tfsdk:"router_ids"`
	Design  types.String `tfsdk:"design"`
	Hub     types.Int64  `tfsdk:"hub_router_id"`
}

const (
	fullMesh     = "full_mesh"
	hubAndSpoke  = "hub_and_spoke"
	maxPeers     = 29
	maxOrderSize = 20
)

func validPeeringName(name string) bool {
	if len(name) == 0 || len(name) > 20 {
		return false
	}
	if name[0] < 'a' || name[0] > 'z' || strings.HasSuffix(name, "-") {
		return false
	}
	for _, c := range name {
		if c != '-' && (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

func NewNetworkPeeringResource() resource.Resource { return &networkPeeringResource{} }
func (r *networkPeeringResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network_peering"
}
func (r *networkPeeringResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{Description: "Connects router networks through the MTN Network Peering catalog workflow. Membership is updated in place and read from network labels. MTN does not expose changes to the design or hub through those labels.", Attributes: map[string]schema.Attribute{
		"id":            computedIDAttribute("Peering group name."),
		"name":          schema.StringAttribute{Required: true, Description: "Group name of 1 to 20 lowercase letters, digits or hyphens. Must start with a letter and end with a letter or digit. Changes replace the group.", PlanModifiers: replace},
		"router_ids":    schema.SetAttribute{Required: true, ElementType: types.Int64Type, Description: "IDs of 2 to 29 routers. All their internal networks participate.", Validators: []validator.Set{setvalidator.SizeBetween(2, maxPeers), setvalidator.ValueInt64sAre(int64validator.AtLeast(1))}},
		"design":        schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString(fullMesh), PlanModifiers: replace, Validators: []validator.String{stringvalidator.OneOf(fullMesh, hubAndSpoke)}, Description: "Topology, either full_mesh (default) or hub_and_spoke. Changes replace the group."},
		"hub_router_id": schema.Int64Attribute{Optional: true, PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()}, Validators: []validator.Int64{int64validator.AtLeast(1)}, Description: "Required for hub_and_spoke only. Must be one of router_ids. Changes replace the group."},
	}}
}

func (m peeringModel) validate(d *diag.Diagnostics) {
	if !m.Name.IsNull() && !m.Name.IsUnknown() && !validPeeringName(m.Name.ValueString()) {
		d.AddAttributeError(path.Root("name"), "Invalid peering group name", "Use 1 to 20 lowercase letters, digits or hyphens. Start with a letter and end with a letter or digit.")
	}
	if m.Design.IsUnknown() || m.Hub.IsUnknown() {
		return
	}
	if m.Design.ValueString() != hubAndSpoke {
		if !m.Hub.IsNull() {
			d.AddError("Unexpected hub router", "Set design to hub_and_spoke to use hub_router_id.")
		}
		return
	}
	if m.Hub.IsNull() {
		d.AddError("Missing hub router", "Set hub_router_id for hub_and_spoke.")
		return
	}
	if m.Routers.IsNull() || m.Routers.IsUnknown() {
		return
	}
	for _, id := range m.Routers.Elements() {
		if id.IsUnknown() || id.Equal(m.Hub) {
			return
		}
	}
	d.AddError("Invalid hub router", "Include hub_router_id in router_ids.")
}
func (r *networkPeeringResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m peeringModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if !resp.Diagnostics.HasError() {
		m.validate(&resp.Diagnostics)
	}
}
func (r *networkPeeringResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.apply(ctx, req.Plan, true, &resp.State, &resp.Diagnostics)
}
func (r *networkPeeringResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.apply(ctx, req.Plan, false, &resp.State, &resp.Diagnostics)
}

func (r *networkPeeringResource) apply(ctx context.Context, plan tfsdk.Plan, create bool, state *tfsdk.State, d *diag.Diagnostics) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	var m peeringModel
	d.Append(plan.Get(ctx, &m)...)
	if d.HasError() {
		return
	}
	m.validate(d)
	var want []int64
	d.Append(m.Routers.ElementsAs(ctx, &want, false)...)
	if d.HasError() {
		return
	}
	name := m.Name.ValueString()
	have, nets, err := r.client.GetPeering(ctx, name)
	if err != nil {
		opError(d, "Read", "Network Peering", err)
		return
	}
	if create && len(nets) > 0 {
		d.AddError("Peering group exists", "Import the existing group or choose a different name.")
		return
	}
	if !create && len(nets) == 0 {
		d.AddError("Peering group missing", "Refresh the plan before changing membership.")
		return
	}
	m.ID = m.Name
	batches, err := m.batches(create, have, want)
	if err != nil {
		opError(d, "Plan", "Network Peering", err)
		return
	}
	for _, batch := range batches {
		if err := r.client.OrderPeering(ctx, batch.config); err != nil {
			opError(d, "Change", "Network Peering", err)
			return
		}
		// Preserve progress if a later order fails.
		var diags diag.Diagnostics
		m.Routers, diags = types.SetValueFrom(ctx, types.Int64Type, batch.members)
		d.Append(diags...)
		d.Append(state.Set(ctx, &m)...)
		if d.HasError() {
			return
		}
	}
	if len(batches) == 0 {
		d.Append(state.Set(ctx, &m)...)
	}
}

type peeringBatch struct {
	config  map[string]any
	members []int64
}

// routersExcept preserves the order of the retained IDs across catalog batches.
func routersExcept(ids, exclude []int64) []int64 {
	excluded := make(map[int64]bool, len(exclude))
	for _, id := range exclude {
		excluded[id] = true
	}
	var result []int64
	for _, id := range ids {
		if !excluded[id] {
			result = append(result, id)
		}
	}
	return result
}

func (m peeringModel) batches(create bool, have, want []int64) ([]peeringBatch, error) {
	name := m.Name.ValueString()
	added := routersExcept(want, have)
	removed := routersExcept(have, want)
	slices.Sort(added)
	// The hub must be in the initial order, even for groups larger than one order.
	if create && !m.Hub.IsNull() {
		i := slices.Index(added, m.Hub.ValueInt64())
		if i < 0 {
			return nil, fmt.Errorf("include the hub router in the initial group")
		}
		added[0], added[i] = added[i], added[0]
	}
	var batches []peeringBatch
	order := func(action string, ids []int64) {
		for batch := range slices.Chunk(ids, maxOrderSize) {
			cfg := map[string]any{"pcxAction": action, "pcxGroup": name, "pcxRouters": batch}
			if create {
				cfg = map[string]any{"pcxAction": "create", "pcxNewGroup": name, "pcxRouters": batch, "pcxDesign": "mesh"}
				if !m.Hub.IsNull() {
					cfg["pcxDesign"] = "hub"
					cfg["pcxHub"] = strconv.FormatInt(m.Hub.ValueInt64(), 10)
				}
			}
			create = false
			if action == "remove" {
				have = routersExcept(have, batch)
			} else {
				have = append(have, batch...)
			}
			batches = append(batches, peeringBatch{cfg, slices.Clone(have)})
		}
	}
	// Free only the capacity needed for additions, keeping two routers throughout.
	first := max(0, len(have)+len(added)-maxPeers)
	if first > len(removed) || first > 0 && len(have)-first < 2 {
		return nil, fmt.Errorf("change membership in stages to keep 2 to 29 routers throughout the update")
	}
	order("remove", removed[:first])
	order("add", added)
	order("remove", removed[first:])
	return batches, nil
}

// Read the live form only for actual changes with known inputs. Terraform
// may still be creating routers, in which case apply performs the check.
func (r *networkPeeringResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if r.client == nil || req.Plan.Raw.IsNull() {
		return
	}
	var m, old peeringModel
	d := &resp.Diagnostics
	d.Append(req.Plan.Get(ctx, &m)...)
	create := req.State.Raw.IsNull()
	if !create {
		d.Append(req.State.Get(ctx, &old)...)
	}
	if d.HasError() || m.Name.IsUnknown() || m.Design.IsUnknown() || m.Hub.IsUnknown() || m.Routers.IsUnknown() {
		return
	}
	for _, id := range m.Routers.Elements() {
		if id.IsUnknown() {
			return
		}
	}
	m.validate(d)
	var have, want []int64
	d.Append(m.Routers.ElementsAs(ctx, &want, false)...)
	create = create || !m.Name.Equal(old.Name) || !m.Design.Equal(old.Design) || !m.Hub.Equal(old.Hub)
	if !create {
		d.Append(old.Routers.ElementsAs(ctx, &have, false)...)
	}
	if d.HasError() {
		return
	}
	batches, err := m.batches(create, have, want)
	if err != nil {
		opError(d, "Plan", "Network Peering", err)
		return
	}
	for _, batch := range batches {
		if err := r.client.ValidateCatalogOrder(ctx, client.CatalogOrderRequest{Code: "pcx-peer", Values: batch.config}); err != nil {
			opError(d, "Validate", "Peering Order", err)
			return
		}
	}
}

func (r *networkPeeringResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m peeringModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ids, nets, err := r.client.GetPeering(ctx, m.ID.ValueString())
	if err != nil {
		opError(&resp.Diagnostics, "Read", "Network Peering", err)
		return
	}
	if len(nets) == 0 {
		resp.State.RemoveResource(ctx)
		return
	}
	m.Routers, _ = types.SetValueFrom(ctx, types.Int64Type, ids)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *networkPeeringResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m peeringModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	if err := r.client.OrderPeering(ctx, map[string]any{"pcxAction": "delete", "pcxGroup": m.ID.ValueString()}); err != nil {
		opError(&resp.Diagnostics, "Delete", "Network Peering", err)
	}
}

func (r *networkPeeringResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	name, hub, hasHub := strings.Cut(req.ID, "/")
	id, err := strconv.ParseInt(hub, 10, 64)
	if !validPeeringName(name) || hasHub && (err != nil || id <= 0) {
		resp.Diagnostics.AddError("Invalid peering import ID", fmt.Sprintf("Expected name or name/hub_router_id, got %q.", req.ID))
		return
	}
	m := peeringModel{Routers: types.SetNull(types.Int64Type), Name: types.StringValue(name), ID: types.StringValue(name), Design: types.StringValue(fullMesh)}
	if hasHub {
		m.Design = types.StringValue(hubAndSpoke)
		m.Hub = types.Int64Value(id)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
