package provider

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

var _ resource.Resource = &networkResource{}
var _ resource.ResourceWithConfigure = &networkResource{}
var _ resource.ResourceWithImportState = &networkResource{}
var _ resource.ResourceWithModifyPlan = &networkResource{}

type networkResource struct {
	provisioningBase
}

type networkResourceModel struct {
	ID                  types.String   `tfsdk:"id"`
	Name                types.String   `tfsdk:"name"`
	Group               types.String   `tfsdk:"group"`
	Type                types.String   `tfsdk:"type"`
	ResourcePool        types.String   `tfsdk:"resource_pool"`
	Description         types.String   `tfsdk:"description"`
	Labels              types.List     `tfsdk:"labels"`
	LabelsAll           types.List     `tfsdk:"labels_all"`
	CIDR                types.String   `tfsdk:"cidr"`
	Gateway             types.String   `tfsdk:"gateway"`
	DNSPrimary          types.String   `tfsdk:"dns_primary"`
	DNSSecondary        types.String   `tfsdk:"dns_secondary"`
	VlanID              types.Int64    `tfsdk:"vlan_id"`
	DHCPServer          types.Bool     `tfsdk:"dhcp_server"`
	AssignPublicIP      types.Bool     `tfsdk:"assign_public_ip"`
	AllowStaticOverride types.Bool     `tfsdk:"allow_static_override"`
	Active              types.Bool     `tfsdk:"active"`
	Visibility          types.String   `tfsdk:"visibility"`
	Code                types.String   `tfsdk:"code"`
	Status              types.String   `tfsdk:"status"`
	CloudID             types.Int64    `tfsdk:"cloud_id"`
	GroupID             types.Int64    `tfsdk:"group_id"`
	TypeID              types.Int64    `tfsdk:"type_id"`
	ResourcePoolID      types.Int64    `tfsdk:"resource_pool_id"`
	Timeouts            timeouts.Value `tfsdk:"timeouts"`
}

func NewNetworkResource() resource.Resource {
	return &networkResource{}
}

func (r *networkResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network"
}

func (r *networkResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	inheritString := []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()}

	resp.Schema = rschema.Schema{
		Description: "Manages a network in an MTN Cloud group. Use a private network to connect VMs and attach its subnets to a router.",
		Attributes: map[string]rschema.Attribute{
			"id":            computedIDAttribute("Numeric identifier of the network."),
			"name":          rschema.StringAttribute{Required: true, Description: "Name of the network."},
			"group":         rschema.StringAttribute{Optional: true, Computed: true, PlanModifiers: inheritString, Description: "Group name. Required here or on the provider at creation. The provider uses the group's first cloud. With a placement policy the group must have exactly one cloud. Changing the group replaces the network."},
			"type":          rschema.StringAttribute{Optional: true, Computed: true, PlanModifiers: inheritString, Description: "Network type name or code (e.g. an OpenStack network type). Changing it forces a new network."},
			"resource_pool": rschema.StringAttribute{Optional: true, Computed: true, PlanModifiers: inheritString, Description: "Project name or pool code. Defaults to the provider project. Set a project for OpenStack networks. Changing the project replaces the network."},
			"description":   rschema.StringAttribute{Optional: true, Description: "Human-readable description of the network."},
			"cidr": rschema.StringAttribute{
				Optional:    true,
				Description: "CIDR block for the network, e.g. `10.0.0.0/24`.",
				Validators:  []validator.String{validCIDR()},
			},
			"gateway":       rschema.StringAttribute{Optional: true, Description: "Gateway IP address for the network."},
			"dns_primary":   rschema.StringAttribute{Optional: true, Description: "Primary DNS server for the network."},
			"dns_secondary": rschema.StringAttribute{Optional: true, Description: "Secondary DNS server for the network."},
			"vlan_id": rschema.Int64Attribute{
				Optional:    true,
				Description: "VLAN ID for the network (1-4094).",
				Validators:  []validator.Int64{int64validator.Between(1, 4094)},
			},
			"dhcp_server":           rschema.BoolAttribute{Computed: true, Optional: true, Description: "Whether DHCP is enabled on the network."},
			"assign_public_ip":      rschema.BoolAttribute{Computed: true, Optional: true, Description: "Whether instances on this network are assigned a public IP."},
			"allow_static_override": rschema.BoolAttribute{Computed: true, Optional: true, Description: "Whether static IP assignment may override DHCP."},
			"active":                rschema.BoolAttribute{Computed: true, Optional: true, Description: "Whether the network is active."},
			"visibility": rschema.StringAttribute{
				Computed: true, Optional: true,
				Description: "Network visibility: `private` or `public`.",
				Validators:  []validator.String{stringvalidator.OneOf("private", "public")},
			},
			"labels": rschema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Labels combined with the provider’s `default_labels` in `labels_all`. The prefix `pcx-group:` is reserved for network peering.",
			},
			"labels_all": rschema.ListAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "Effective labels: the provider's default_labels merged (union) with `labels`.",
			},
			"code":             rschema.StringAttribute{Computed: true, Description: "Code of the network."},
			"status":           rschema.StringAttribute{Computed: true, Description: "Current status of the network."},
			"cloud_id":         rschema.Int64Attribute{Computed: true, Description: "ID of the cloud/zone the network was created in (the group's first cloud)."},
			"group_id":         rschema.Int64Attribute{Computed: true, Description: "Resolved numeric ID of the group."},
			"type_id":          rschema.Int64Attribute{Computed: true, Description: "Resolved numeric ID of the network type."},
			"resource_pool_id": rschema.Int64Attribute{Computed: true, Description: "Resolved numeric ID of the resource pool."},
		},
		Blocks: map[string]rschema.Block{
			"timeouts": timeouts.Block(ctx, timeouts.Opts{
				Create: true,
				Read:   true,
				Update: true,
				Delete: true,
			}),
		},
	}
}

// MTN rejects IPv6 in the primary OpenStack network fields. Keep existing
// networks readable and deletable even when their metadata differs.
func (r *networkResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if r.checkSpendingPlan(ctx, req, resp) {
		return
	}
	if req.Plan.Raw.IsNull() {
		return
	}
	var plan networkResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	guarded := r.client != nil && r.client.PlacementEnforced()
	replace := !req.State.Raw.IsNull()
	if replace {
		var prior networkResourceModel
		resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if plan.Group.Equal(prior.Group) {
			r.checkProjectChange(ctx, prior.ResourcePool, plan.ResourcePool, prior.CloudID.ValueInt64(), prior.GroupID.ValueInt64(), fmt.Sprintf("pool-%d", prior.ResourcePoolID.ValueInt64()), &resp.Diagnostics)
			if resp.Diagnostics.HasError() {
				return
			}
		}
		// Attribute-level replacement paths may be absent from ModifyPlan.
		if len(resp.RequiresReplace) == 0 && plan.Group.Equal(prior.Group) && plan.ResourcePool.Equal(prior.ResourcePool) && plan.Type.Equal(prior.Type) {
			if guarded && plan.CIDR.ValueString() != "" && !plan.CIDR.Equal(prior.CIDR) {
				resp.Diagnostics.AddError("Network CIDR change blocked", "A placement policy prohibits changing the CIDR of an existing network.")
			}
			return // An existing network can be approved by ID alone.
		}
	}
	switch plan.Type.ValueString() {
	case "openstackPrivate", "OpenStack Private Network":
		if prefix, err := netip.ParsePrefix(plan.CIDR.ValueString()); err == nil && prefix.Addr().Is6() {
			resp.Diagnostics.AddAttributeError(path.Root("cidr"), "Unsupported IPv6 network CIDR", "MTN requires an IPv4 CIDR for the primary subnet of an openstackPrivate network.")
		}
		if gateway, err := netip.ParseAddr(plan.Gateway.ValueString()); err == nil && gateway.Is6() {
			resp.Diagnostics.AddAttributeError(path.Root("gateway"), "Unsupported IPv6 network gateway", "MTN requires an IPv4 gateway for the primary subnet of an openstackPrivate network.")
		}
	}
	if guarded && !resp.Diagnostics.HasError() {
		r.checkNetworkPlacement(ctx, req, resp, replace)
	}
}

func (r *networkResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.spendingBlocked(ctx, &resp.Diagnostics) {
		return
	}
	var plan networkResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	createTimeout, diags := plan.Timeouts.Create(ctx, 10*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	resolved, err := r.resolveNetwork(ctx, plan)
	if err != nil {
		resp.Diagnostics.AddError("Resolve MTN Cloud Network Inputs Failed", err.Error())
		return
	}
	// Record resolved values for inherited Optional+Computed inputs.
	plan.Group = types.StringValue(resolved.GroupName)
	plan.ResourcePool = optionalString(resolved.ResourcePoolName)
	resp.Diagnostics.Append(r.setNetworkLabelsAll(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	input := r.networkInput(ctx, plan, resolved)
	if len(client.PeeringLabels(input.Labels)) > 0 {
		resp.Diagnostics.AddError("Reserved network label", "Labels starting with pcx-group: are managed by MTN Network Peering.")
		return
	}
	created, err := r.client.CreateNetwork(ctx, input)
	if err != nil {
		opError(&resp.Diagnostics, "Create", "Network", err)
		return
	}
	if created.ID <= 0 {
		resp.Diagnostics.AddError("Missing network ID", "MTN returned no usable ID. Check the project before retrying.")
		return
	}
	// Record the allocation before polling, while the create context is valid.
	partial := plan
	setNetworkComputed(&partial, created)
	if r.client.PlacementEnforced() {
		// MTN may return only the new ID before publishing the subnet. Keep
		// the requested tuple for the next guarded refresh, even on timeout.
		partial.GroupID = types.Int64Value(resolved.GroupID)
		partial.CloudID = types.Int64Value(resolved.CloudID)
		partial.ResourcePoolID = types.Int64Value(*resolved.ResourcePoolID)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &partial)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if resolved.ResourcePoolID != nil {
		ctx = r.client.WithPlacement(ctx, resolved.GroupID, resolved.CloudID, *resolved.ResourcePoolID)
	}
	var network *client.Network
	if firstNonEmpty(created.Type.Code, resolved.TypeCode) == "openstackPrivate" && input.CIDR != "" {
		network, err = r.client.WaitForNetworkSubnet(ctx, created.ID)
	} else {
		network, err = r.client.GetNetwork(ctx, created.ID)
	}
	if err != nil {
		resp.Diagnostics.AddError("Confirm MTN Cloud Network Failed", fmt.Sprintf("Network %d was created but could not be confirmed: %v", created.ID, err))
		return
	}
	setNetworkComputed(&plan, network)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *networkResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state networkResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Imports have no prior placement. Bind future reads once IDs are known.
	if !state.GroupID.IsNull() || !state.CloudID.IsNull() || !state.ResourcePoolID.IsNull() {
		ctx = r.client.WithPlacement(ctx, state.GroupID.ValueInt64(), state.CloudID.ValueInt64(), state.ResourcePoolID.ValueInt64())
	}
	id, ok := parseID(state.ID, "Network", &resp.Diagnostics)
	if !ok {
		return
	}
	network, err := r.client.GetNetwork(ctx, id)
	if handleReadError(ctx, err, "Network", &resp.State, &resp.Diagnostics) {
		return
	}
	// Placement and attachments may disappear before the resource itself.
	if !state.Name.IsNull() && client.RemovalPending(network.Status) {
		state.Status = types.StringValue(network.Status)
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
	if err := r.placementNames(ctx, network.Group, network.ZonePool, network.Zone.ID, &state.Group, &state.ResourcePool); err != nil {
		opError(&resp.Diagnostics, "Resolve", "Network Placement", err)
		return
	}
	if network.Type.ID > 0 && network.Type.Name == "" && network.Type.Code == "" && (state.Type.IsNull() || state.TypeID.ValueInt64() != network.Type.ID) {
		ref, err := r.client.NetworkTypeByID(ctx, network.Type.ID)
		if err != nil {
			opError(&resp.Diagnostics, "Resolve", "Network Type", err)
			return
		}
		network.Type = ref
	}
	if network.Name == "" || (state.Name.IsNull() && (state.Group.IsNull() || (network.Type.Code == "" && network.Type.Name == ""))) {
		resp.Diagnostics.AddError("Incomplete network response", "Cannot reconstruct network name, type and group safely. Check the network details and group permissions before importing.")
		return
	}
	state.Name = types.StringValue(network.Name)
	state.Description = optionalString(network.Description)
	state.CIDR = optionalString(network.CIDR)
	state.Gateway = optionalString(network.Gateway)
	state.DNSPrimary = optionalString(network.DNSPrimary)
	state.DNSSecondary = optionalString(network.DNSSecondary)
	state.VlanID = maybeInt64(network.VlanID)
	setNetworkComputed(&state, network)
	var d diag.Diagnostics
	network.Labels = slices.DeleteFunc(network.Labels, func(label string) bool { return strings.HasPrefix(label, "pcx-group:") })
	state.Labels, state.LabelsAll, d = observedLabels(ctx, state.Labels, state.LabelsAll, r.defaults.DefaultLabels, network.Labels)
	resp.Diagnostics.Append(d...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *networkResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan networkResourceModel
	var state networkResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	updateTimeout, diags := plan.Timeouts.Update(ctx, 10*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()

	ctx = r.client.WithPlacement(ctx, state.GroupID.ValueInt64(), state.CloudID.ValueInt64(), state.ResourcePoolID.ValueInt64())
	id, ok := parseID(state.ID, "Network", &resp.Diagnostics)
	if !ok {
		return
	}
	input := r.networkInput(ctx, plan, resolvedNetwork{})
	if len(client.PeeringLabels(input.Labels)) > 0 {
		resp.Diagnostics.AddError("Reserved network label", "Labels starting with pcx-group: are managed by MTN Network Peering.")
		return
	}
	current, err := r.client.GetNetwork(ctx, id)
	if err != nil {
		opError(&resp.Diagnostics, "Read", "Network", err)
		return
	}
	input.Labels = append(input.Labels, client.PeeringLabels(current.Labels)...)
	if _, err := r.client.UpdateNetwork(ctx, id, input); err != nil {
		opError(&resp.Diagnostics, "Update", "Network", err)
		return
	}
	network, err := r.client.GetNetwork(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Read MTN Cloud Network Failed", err.Error())
		return
	}
	setNetworkComputed(&plan, network)
	resp.Diagnostics.Append(r.setNetworkLabelsAll(ctx, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *networkResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state networkResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	deleteTimeout, diags := state.Timeouts.Delete(ctx, 10*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()

	ctx = r.client.WithPlacement(ctx, state.GroupID.ValueInt64(), state.CloudID.ValueInt64(), state.ResourcePoolID.ValueInt64())
	id, ok := parseID(state.ID, "Network", &resp.Diagnostics)
	if !ok {
		return
	}
	if err := r.client.DeleteNetworkAndWait(ctx, id); err != nil {
		opError(&resp.Diagnostics, "Delete", "Network", err)
	}
}

func (r *networkResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, pathRootID(), req, resp)
}

type resolvedNetwork struct {
	TypeCode         string
	GroupName        string
	GroupID          int64
	CloudID          int64
	TypeID           *int64
	ResourcePoolID   *int64
	ResourcePoolName string
}

func (r *networkResource) resolveNetwork(ctx context.Context, plan networkResourceModel) (resolvedNetwork, error) {
	groupName := firstNonEmpty(plan.Group.ValueString(), r.defaults.Group)
	if groupName == "" {
		return resolvedNetwork{}, fmt.Errorf("`group` is required: set it on the resource or as a provider-level default")
	}
	group, err := r.client.GetGroupByName(ctx, groupName)
	if err != nil {
		return resolvedNetwork{}, err
	}
	if err := r.checkProvisioningCloud(group); err != nil {
		return resolvedNetwork{}, err
	}
	resolved := resolvedNetwork{GroupName: groupName, GroupID: group.ID, CloudID: group.CloudIDs[0]}

	if !plan.Type.IsNull() && plan.Type.ValueString() != "" {
		networkType, err := r.client.GetNetworkTypeByName(ctx, plan.Type.ValueString(), false)
		if err != nil {
			return resolvedNetwork{}, err
		}
		resolved.TypeID = &networkType.ID
		resolved.TypeCode = networkType.Code
	}
	if poolName := firstNonEmpty(plan.ResourcePool.ValueString(), r.defaults.ResourcePool); poolName != "" {
		pool, err := r.client.GetResourcePool(ctx, poolName, group)
		if err != nil {
			return resolvedNetwork{}, err
		}
		resolved.ResourcePoolID = &pool.ID
		resolved.ResourcePoolName = firstNonEmpty(plan.ResourcePool.ValueString(), r.defaults.ResourcePool, pool.Name, pool.Code)
	}
	return resolved, nil
}

func (r *networkResource) networkInput(ctx context.Context, plan networkResourceModel, resolved resolvedNetwork) client.NetworkInput {
	return client.NetworkInput{
		Name:                plan.Name.ValueString(),
		GroupID:             resolved.GroupID,
		CloudID:             resolved.CloudID,
		TypeID:              resolved.TypeID,
		ResourcePoolID:      resolved.ResourcePoolID,
		Description:         plan.Description.ValueString(),
		Labels:              mergeLabels(r.defaults.DefaultLabels, stringList(ctx, plan.Labels)),
		CIDR:                plan.CIDR.ValueString(),
		Gateway:             plan.Gateway.ValueString(),
		DNSPrimary:          plan.DNSPrimary.ValueString(),
		DNSSecondary:        plan.DNSSecondary.ValueString(),
		VlanID:              int64Ptr(plan.VlanID),
		DHCPServer:          boolPtr(plan.DHCPServer),
		AssignPublicIP:      boolPtr(plan.AssignPublicIP),
		AllowStaticOverride: boolPtr(plan.AllowStaticOverride),
		Active:              boolPtr(plan.Active),
		Visibility:          plan.Visibility.ValueString(),
	}
}

// setNetworkLabelsAll fills labels_all with the effective labels (provider
// default_labels merged with the resource's own labels).
func (r *networkResource) setNetworkLabelsAll(ctx context.Context, data *networkResourceModel) diag.Diagnostics {
	labels := mergeLabels(r.defaults.DefaultLabels, stringList(ctx, data.Labels))
	labelsAll, diags := types.ListValueFrom(ctx, types.StringType, labels)
	data.LabelsAll = labelsAll
	return diags
}

func setNetworkComputed(data *networkResourceModel, network *client.Network) {
	data.ID = types.StringValue(strconv.FormatInt(network.ID, 10))
	data.Code = optionalString(network.Code)
	// MTN chooses these values when the user omits them.
	if data.Type.ValueString() != network.Type.Name || network.Type.Name == "" {
		data.Type = mergeAPIString(data.Type, firstNonEmpty(network.Type.Code, network.Type.Name))
	}
	data.Active = mergeAPIBool(data.Active, network.Active)
	data.DHCPServer = mergeAPIBool(data.DHCPServer, network.DHCPServer)
	data.AssignPublicIP = mergeAPIBool(data.AssignPublicIP, network.AssignPublicIP)
	data.AllowStaticOverride = mergeAPIBool(data.AllowStaticOverride, network.AllowStaticOverride)
	data.Visibility = mergeAPIString(data.Visibility, network.Visibility)
	data.Status = optionalString(network.Status)
	data.CloudID = int64ValueOrNull(network.Zone.ID)
	data.GroupID = int64ValueOrNull(network.Group.ID)
	data.TypeID = int64ValueOrNull(network.Type.ID)
	data.ResourcePoolID = int64ValueOrNull(network.ZonePool.ID)
}

func int64ValueOrNull(value int64) types.Int64 {
	if value == 0 {
		return types.Int64Null()
	}
	return types.Int64Value(value)
}
