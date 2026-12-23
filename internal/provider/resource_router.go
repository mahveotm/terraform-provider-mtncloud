package provider

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

var _ resource.Resource = &routerResource{}
var _ resource.ResourceWithConfigure = &routerResource{}
var _ resource.ResourceWithImportState = &routerResource{}

type routerResource struct{ provisioningBase }
type routerModel struct {
	ID                types.String `tfsdk:"id"`
	Name              types.String `tfsdk:"name"`
	Type              types.String `tfsdk:"type"`
	Group             types.String `tfsdk:"group"`
	CloudID           types.Int64  `tfsdk:"cloud_id"`
	Enabled           types.Bool   `tfsdk:"enabled"`
	ResourcePool      types.String `tfsdk:"resource_pool"`
	SubnetIDs         types.Set    `tfsdk:"internal_subnet_ids"`
	ExternalNetworkID types.Int64  `tfsdk:"external_network_id"`
	Status            types.String `tfsdk:"status"`
	ExternalIP        types.String `tfsdk:"external_ip"`
}

func NewRouterResource() resource.Resource { return &routerResource{} }
func (r *routerResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_router"
}
func (r *routerResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = rschema.Schema{
		Description: "Manages an MTN Cloud router. The MTN neutronRouter type is selected automatically.",
		Attributes: map[string]rschema.Attribute{
			"id":                  computedIDAttribute("Numeric router ID."),
			"name":                rschema.StringAttribute{Required: true, PlanModifiers: replace, Description: "Router name. Changes replace the router."},
			"type":                rschema.StringAttribute{Computed: true, Description: "MTN router backend code (neutronRouter)."},
			"group":               rschema.StringAttribute{Optional: true, Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()}, Description: "Group name. Required here or on the provider at creation. Changes replace the router. Shared routers are unsupported."},
			"cloud_id":            rschema.Int64Attribute{Optional: true, Computed: true, Validators: []validator.Int64{int64validator.AtLeast(1)}, PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace(), int64planmodifier.UseStateForUnknown()}, Description: "Cloud ID. Set it here if the group has multiple clouds. The router does not inherit the provider’s `cloud_id`. Changes replace the router."},
			"enabled":             rschema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true), Description: "Whether the router is enabled. Defaults to `true` and updates in place."},
			"resource_pool":       rschema.StringAttribute{Optional: true, Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()}, Description: "Project name or pool code. Required here or as the provider project at creation. Changes replace the router."},
			"internal_subnet_ids": rschema.SetAttribute{Required: true, ElementType: types.Int64Type, Validators: []validator.Set{setvalidator.SizeAtLeast(1), setvalidator.ValueInt64sAre(int64validator.AtLeast(1))}, Description: "One or more subnet IDs in the selected project. Use `subnet_ids` from the `mtncloud_network` data source. Attachments update in place."},
			"external_network_id": rschema.Int64Attribute{Optional: true, Validators: []validator.Int64{int64validator.AtLeast(1)}, Description: "Numeric MTN Cloud network ID from `mtncloud_external_network`. Removing it detaches the gateway. Changing the gateway can change the external IP."},
			"status":              rschema.StringAttribute{Computed: true, Description: "Observed MTN router status. Creation and updates wait up to five minutes for readiness."},
			"external_ip":         rschema.StringAttribute{Computed: true, Description: "External IP, if assigned."},
		},
	}
}
func (r *routerResource) createFields(ctx context.Context, data *routerModel) (map[string]any, error) {
	fields := map[string]any{}
	scope, err := resolveRouterScope(ctx, r.client, r.defaults, data.Group.ValueString(), data.ResourcePool.ValueString(), data.CloudID.ValueInt64())
	if err != nil {
		return nil, err
	}
	routerType, err := r.client.GetRouterTypeByName(ctx, client.MTNRouterTypeCode)
	if err != nil {
		return nil, err
	}
	if routerType.Code != client.MTNRouterTypeCode || routerType.HasNetworkServer || !routerType.Creatable {
		return nil, fmt.Errorf("router type %q does not support creation", client.MTNRouterTypeCode)
	}
	fields["name"] = data.Name.ValueString()
	fields["type"] = map[string]any{"id": routerType.ID}
	fields["site"] = map[string]any{"id": scope.Group.ID}
	fields["enabled"] = data.Enabled.ValueBool()
	data.Group = types.StringValue(scope.Group.Name)
	fields["zone"] = map[string]any{"id": scope.CloudID}
	data.CloudID = types.Int64Value(scope.CloudID)
	data.Type = types.StringValue(client.MTNRouterTypeCode)
	fields["poolId"] = scope.Pool.Code
	// The REST provisioning backend reads the project from config.poolId.
	fields["config"] = map[string]any{"poolId": scope.Pool.Code}
	poolName := data.ResourcePool.ValueString()
	if poolName == "" {
		poolName = r.defaults.ResourcePool
	}
	data.ResourcePool = types.StringValue(poolName)
	var ids []int64
	if diags := data.SubnetIDs.ElementsAs(ctx, &ids, false); diags.HasError() {
		return nil, fmt.Errorf("invalid internal_subnet_ids")
	}
	interfaces := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		interfaces = append(interfaces, map[string]any{"networkSubnet": map[string]any{"id": id}})
	}
	fields["interfaces"] = interfaces
	if !data.ExternalNetworkID.IsNull() {
		fields["externalNetwork"] = map[string]any{"id": data.ExternalNetworkID.ValueInt64()}
	}

	return fields, nil
}
func (r *routerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.spendingBlocked(ctx, &resp.Diagnostics) {
		return
	}
	var data routerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	fields, err := r.createFields(ctx, &data)
	if err != nil {
		opError(&resp.Diagnostics, "Resolve", "Router", err)
		return
	}
	id, err := r.client.CreateRouter(ctx, fields)
	if err != nil {
		opError(&resp.Diagnostics, "Create", "Router", err)
		return
	}
	data.ID = types.StringValue(strconv.FormatInt(id, 10))
	data.Status = types.StringNull()
	data.ExternalIP = types.StringNull()
	// Persist the ID even if the follow-up read fails, avoiding orphaned routers.
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	router, err := r.client.WaitForRouter(waitCtx, id, false)
	if err != nil {
		opError(&resp.Diagnostics, "Wait for Created", "Router", err)
		return
	}
	data.Status = optionalString(router.Status)
	data.ExternalIP = optionalString(router.ExternalIP)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
func (r *routerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data routerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, ok := parseID(data.ID, "Router", &resp.Diagnostics)
	if !ok {
		return
	}
	router, err := r.client.GetRouter(ctx, id)
	if handleReadError(ctx, err, "Router", &resp.State, &resp.Diagnostics) {
		return
	}
	data.Name = types.StringValue(router.Name)
	data.Enabled = types.BoolValue(bool(router.Enabled))
	if data.Type.IsNull() || (data.Type.ValueString() != router.Type.Name && data.Type.ValueString() != router.Type.Code) {
		data.Type = types.StringValue(router.Type.Code)
	}
	if router.Site.Name != "" {
		data.Group = types.StringValue(router.Site.Name)
	} else if router.Site.ID > 0 {
		group, err := r.client.GetGroup(ctx, router.Site.ID)
		if err != nil {
			opError(&resp.Diagnostics, "Read", "Router Group", err)
			return
		}
		data.Group = types.StringValue(group.Name)
	}
	if router.Type.Code != client.MTNRouterTypeCode {
		resp.Diagnostics.AddError("Unsupported Router", "Only MTN neutronRouter resources are supported.")
		return
	}
	if router.Zone.ID > 0 {
		data.CloudID = types.Int64Value(router.Zone.ID)
	}

	var subnetIDs []int64
	var pool *client.RouterRef
	for _, iface := range router.Interfaces {
		if iface.Network.ID <= 0 || iface.Network.ID == router.ExternalNetwork.ID {
			continue
		}
		network, err := r.client.GetRouterNetwork(ctx, iface.Network.ID)
		if err != nil {
			opError(&resp.Diagnostics, "Read", "Router Network", err)
			return
		}
		pool = &network.ZonePool
		// MTN can clear the interface CIDR after a PUT while retaining the
		// network ID. Only a single subnet is unambiguous in that case.
		var matched int64
		for _, subnet := range network.Subnets {
			if (iface.CIDR == "" && len(network.Subnets) == 1) || (iface.CIDR != "" && subnet.CIDR == iface.CIDR) {
				if matched != 0 {
					matched = 0
					break
				}
				matched = subnet.ID
			}
		}
		if matched <= 0 {
			resp.Diagnostics.AddError("Cannot identify router subnet", fmt.Sprintf("Router %d network %d has no unique subnet matching interface CIDR %q.", id, iface.Network.ID, iface.CIDR))
			return
		}
		subnetIDs = append(subnetIDs, matched)
	}
	value, diags := types.SetValueFrom(ctx, types.Int64Type, subnetIDs)
	resp.Diagnostics.Append(diags...)
	data.SubnetIDs = value
	if pool != nil && pool.ID > 0 {
		code := fmt.Sprintf("pool-%d", pool.ID)
		if data.ResourcePool.IsNull() || (data.ResourcePool.ValueString() != pool.Name && data.ResourcePool.ValueString() != code) {
			data.ResourcePool = types.StringValue(code)
		}
	}
	if router.ExternalNetwork.ID > 0 {
		data.ExternalNetworkID = types.Int64Value(router.ExternalNetwork.ID)
	} else {
		data.ExternalNetworkID = types.Int64Null()
	}

	data.Status = optionalString(router.Status)
	data.ExternalIP = optionalString(router.ExternalIP)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
func (r *routerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state routerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, ok := parseID(state.ID, "Router", &resp.Diagnostics)
	if !ok {
		return
	}
	var ids []int64
	resp.Diagnostics.Append(plan.SubnetIDs.ElementsAs(ctx, &ids, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.UpdateRouter(ctx, id, plan.Enabled.ValueBool(), ids, state.ExternalNetworkID.ValueInt64(), plan.ExternalNetworkID.ValueInt64()); err != nil {
		opError(&resp.Diagnostics, "Update", "Router", err)
		return
	}
	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	router, err := r.client.WaitForRouter(waitCtx, id, false)
	if err != nil {
		opError(&resp.Diagnostics, "Wait for Updated", "Router", err)
		return
	}
	plan.Type = state.Type
	plan.Status = optionalString(router.Status)
	plan.ExternalIP = optionalString(router.ExternalIP)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}
func (r *routerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data routerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, ok := parseID(data.ID, "Router", &resp.Diagnostics)
	if !ok {
		return
	}
	router, err := r.client.GetRouter(ctx, id)
	if client.IsNotFound(err) {
		return
	}
	if err != nil {
		opError(&resp.Diagnostics, "Check", "Router", err)
		return
	}
	for _, networkID := range router.InternalNetworkIDs() {
		network, err := r.client.GetNetwork(ctx, networkID)
		if err != nil {
			opError(&resp.Diagnostics, "Check", "Router Network", err)
			return
		}
		if labels := client.PeeringLabels(network.Labels); len(labels) > 0 {
			resp.Diagnostics.AddError("Router belongs to a peering group", fmt.Sprintf("Remove router %d from %v before deleting it. MTN Cloud may otherwise disconnect its networks before refusing deletion.", id, labels))
			return
		}
	}
	if err := r.client.DeleteRouter(ctx, id); err != nil {
		if !client.IsNotFound(err) {
			opError(&resp.Diagnostics, "Delete", "Router", err)
		}
		return
	}
	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if _, err := r.client.WaitForRouter(waitCtx, id, true); err != nil {
		opError(&resp.Diagnostics, "Wait for Deleted", "Router", err)
	}
}
func (r *routerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, pathRootID(), req, resp)
}
