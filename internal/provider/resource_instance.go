package provider

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

var _ resource.Resource = &instanceResource{}
var _ resource.ResourceWithConfigure = &instanceResource{}
var _ resource.ResourceWithImportState = &instanceResource{}

type instanceResource struct {
	provisioningBase
}

type instanceResourceModel struct {
	ID                   types.String   `tfsdk:"id"`
	Name                 types.String   `tfsdk:"name"`
	Group                types.String   `tfsdk:"group"`
	Type                 types.String   `tfsdk:"type"`
	Plan                 types.String   `tfsdk:"plan"`
	ResourcePool         types.String   `tfsdk:"resource_pool"`
	Description          types.String   `tfsdk:"description"`
	Environment          types.String   `tfsdk:"environment"`
	Labels               types.List     `tfsdk:"labels"`
	LabelsAll            types.List     `tfsdk:"labels_all"`
	Tags                 types.Map      `tfsdk:"tags"`
	TagsAll              types.Map      `tfsdk:"tags_all"`
	AvailabilityZone     types.String   `tfsdk:"availability_zone"`
	SecurityGroup        types.String   `tfsdk:"security_group"`
	SecurityGroups       types.List     `tfsdk:"security_groups"`
	NetworkID            types.Int64    `tfsdk:"network_id"`
	AdditionalNetworkIDs types.Set      `tfsdk:"additional_network_ids"`
	DataVolumes          types.Set      `tfsdk:"data_volumes"`
	FloatingIPPool       types.String   `tfsdk:"floating_ip_pool"`
	PowerState           types.String   `tfsdk:"power_state"`
	OSExternalNetworkID  types.String   `tfsdk:"os_external_network_id"`
	AgentStatus          types.String   `tfsdk:"agent_status"`
	AgentSource          types.String   `tfsdk:"agent_source"`
	AgentVersion         types.String   `tfsdk:"agent_version"`
	InstallAgent         types.Bool     `tfsdk:"install_agent"`
	CreateUser           types.Bool     `tfsdk:"create_user"`
	WorkflowID           types.Int64    `tfsdk:"workflow_id"`
	ShutdownDays         types.Int64    `tfsdk:"shutdown_days"`
	ExpireDays           types.Int64    `tfsdk:"expire_days"`
	CreateBackup         types.Bool     `tfsdk:"create_backup"`
	WaitForReady         types.Bool     `tfsdk:"wait_for_ready"`
	Status               types.String   `tfsdk:"status"`
	PrimaryIP            types.String   `tfsdk:"primary_ip"`
	ExternalIP           types.String   `tfsdk:"external_ip"`
	CloudID              types.Int64    `tfsdk:"cloud_id"`
	GroupID              types.Int64    `tfsdk:"group_id"`
	LayoutID             types.Int64    `tfsdk:"layout_id"`
	PlanID               types.Int64    `tfsdk:"plan_id"`
	ResourcePoolID       types.String   `tfsdk:"resource_pool_id"`
	RecoveryProtection   types.List     `tfsdk:"recovery_protection"`
	Timeouts             timeouts.Value `tfsdk:"timeouts"`
}

func NewInstanceResource() resource.Resource {
	return &instanceResource{}
}

func (r *instanceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_instance"
}

func (r *instanceResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replaceString := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	replaceBool := []planmodifier.Bool{boolplanmodifier.RequiresReplace()}
	replaceInt64 := []planmodifier.Int64{int64planmodifier.RequiresReplace()}
	// Inherited Optional+Computed fields: force replacement when changed, but keep
	// the resolved value across updates when left unset.
	inheritString := []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()}

	resp.Schema = rschema.Schema{
		Description: "Manages the lifecycle of an MTN Cloud virtual machine (VM), including deletion.",
		Attributes: map[string]rschema.Attribute{
			"id":                computedIDAttribute("Numeric identifier of the instance."),
			"name":              rschema.StringAttribute{Required: true, PlanModifiers: replaceString, Description: "Name of the instance. Changing it forces a new instance."},
			"group":             rschema.StringAttribute{Optional: true, Computed: true, PlanModifiers: inheritString, Description: "Group name. Required here or on the provider at creation. The provider uses the group's first cloud. With a placement policy the group must have exactly one cloud. Changing the group replaces the VM."},
			"type":              rschema.StringAttribute{Required: true, PlanModifiers: replaceString, Description: "Instance type code (e.g. `MTN-CS10`). Changing it forces a new instance."},
			"plan":              rschema.StringAttribute{Required: true, Description: "Service plan name, code or numeric ID in the target project, for example `G2S4`. Changing the plan can restart the VM."},
			"resource_pool":     rschema.StringAttribute{Optional: true, Computed: true, PlanModifiers: inheritString, Description: "Project name or pool code. Defaults to the provider project. Without a default, the provider can select a project automatically only when exactly one is available. Changing the project replaces the VM."},
			"description":       rschema.StringAttribute{Optional: true, Description: "Human-readable description of the instance."},
			"environment":       rschema.StringAttribute{Optional: true, Description: "Environment the instance belongs to (e.g. `production`)."},
			"availability_zone": rschema.StringAttribute{Optional: true, Computed: true, PlanModifiers: inheritString, Description: "Availability zone. Defaults to the provider's `availability_zone`. Changing it forces a new instance."},
			"security_group":    rschema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("default"), Description: "Primary security group name. Defaults to `default`."},
			"network_id": rschema.Int64Attribute{
				Optional: true, Computed: true,
				Validators:    []validator.Int64{int64validator.AtLeast(1)},
				PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace(), int64planmodifier.UseStateForUnknown()},
				Description:   "Primary network ID in the selected project. Required for new instances. Changing the network replaces the instance.",
			},
			"additional_network_ids": rschema.SetAttribute{
				Optional: true, Computed: true, ElementType: types.Int64Type, PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
				Description: "Secondary network IDs in the same project. Additions require one running server and can interrupt service. Removal and edits are blocked. Omit to preserve existing interfaces.",
			},
			"data_volumes": rschema.SetNestedAttribute{
				Optional: true, Computed: true, PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
				Description: "Data disks provisioned alongside the root disk. Additions require one running server and can interrupt service. Removal and edits are blocked. Omit to preserve existing disks.",
				NestedObject: rschema.NestedAttributeObject{Attributes: map[string]rschema.Attribute{
					"name":    rschema.StringAttribute{Required: true, Description: "Unique data disk name other than root."},
					"size_gb": rschema.Int64Attribute{Required: true, Description: "Disk size in GiB.", Validators: []validator.Int64{int64validator.AtLeast(1)}},
				}},
			},
			"floating_ip_pool":       rschema.StringAttribute{Optional: true, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}, Description: "Project floating IP pool name. Removing this detaches the managed address from the VM. Requires wait_for_ready."},
			"power_state":            rschema.StringAttribute{Optional: true, Validators: []validator.String{stringvalidator.OneOf("running", "stopped", "suspended")}, Description: "Desired power state (running, stopped or suspended). Omit to leave power unmanaged. Requires wait_for_ready."},
			"os_external_network_id": rschema.StringAttribute{Optional: true, PlanModifiers: replaceString, Description: "ID of the external (OpenStack) network to attach. Changing it forces a new instance."},
			"agent_status":           rschema.StringAttribute{Computed: true, Description: "Agent installation evidence reported by MTN. Values are `installed`, `not_installed`, `not_requested`, `unverified` and `restricted`."},
			"agent_source":           rschema.StringAttribute{Computed: true, Description: "Source of the observed agent fields (`instance`, `container` or `server`), when available."},
			"agent_version":          rschema.StringAttribute{Computed: true, Description: "Management agent version reported by MTN, when available."},
			"install_agent": rschema.BoolAttribute{
				Optional: true, Computed: true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown(), boolplanmodifier.RequiresReplace()},
				Description:   "Install the management agent. When omitted, the provider checks the primary network for a router with an external network at creation. Set `true` or `false` to override detection. Changing the value replaces the instance.",
			},
			"create_user":    rschema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true), PlanModifiers: replaceBool, Description: "Whether to create a cloud-init user on provisioning. Defaults to `true`. Changing it forces a new instance."},
			"workflow_id":    rschema.Int64Attribute{Optional: true, PlanModifiers: replaceInt64, Description: "ID of a provisioning workflow to run at create time. Changing it forces a new instance.", Validators: []validator.Int64{int64validator.AtLeast(1)}},
			"shutdown_days":  rschema.Int64Attribute{Optional: true, PlanModifiers: replaceInt64, Description: "Positive number of days before automatic shutdown. Changing a recorded value replaces the VM. Omit if the existing VM has no recorded value.", Validators: []validator.Int64{int64validator.AtLeast(1)}},
			"expire_days":    rschema.Int64Attribute{Optional: true, PlanModifiers: replaceInt64, Description: "Positive number of days before automatic expiry. Changing a recorded value replaces the VM. Omit if the existing VM has no recorded value.", Validators: []validator.Int64{int64validator.AtLeast(1)}},
			"create_backup":  rschema.BoolAttribute{Optional: true, PlanModifiers: replaceBool, Description: "Request backups during provisioning. Changing a recorded value replaces the VM. If absent from state for an existing VM, omit this argument even when the desired value is `false`."},
			"wait_for_ready": rschema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true), Description: "Wait for the new VM to reach `running` before applying any requested power state. Defaults to `true`. Required for placement policy checks, `power_state` and `floating_ip_pool`."},
			"labels": rschema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Labels applied to the instance. Merged with the provider's default_labels into `labels_all`.",
			},
			"labels_all": rschema.ListAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "Effective labels: the provider's default_labels merged (union) with `labels`.",
			},
			"tags": rschema.MapAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Tags applied to the instance. Merged with the provider's default_tags into `tags_all`.",
			},
			"tags_all": rschema.MapAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "Effective tags: the provider's default_tags merged with `tags` (resource values win).",
			},
			"security_groups": rschema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Additional security group names to attach to the instance.",
			},
			"status":           rschema.StringAttribute{Computed: true, Description: "Current status of the instance."},
			"primary_ip":       rschema.StringAttribute{Computed: true, Description: "Primary (internal) IP address of the instance."},
			"external_ip":      rschema.StringAttribute{Computed: true, Description: "External/public IP address of the instance, if assigned."},
			"cloud_id":         rschema.Int64Attribute{Computed: true, Description: "ID of the cloud/zone the instance was provisioned in."},
			"group_id":         rschema.Int64Attribute{Computed: true, Description: "Resolved numeric ID of the group."},
			"layout_id":        rschema.Int64Attribute{Computed: true, Description: "Resolved instance type layout ID used to provision."},
			"plan_id":          rschema.Int64Attribute{Computed: true, Description: "Resolved numeric ID of the service plan."},
			"resource_pool_id": rschema.StringAttribute{Computed: true, Description: "Resolved resource pool ID (e.g. `pool-123`)."},
		},
		Blocks: map[string]rschema.Block{
			"recovery_protection": recoveryProtectionBlock(),
			"timeouts": timeouts.Block(ctx, timeouts.Opts{
				Create: true,
				Read:   true,
				Update: true,
				Delete: true,
			}),
		},
	}
}

func (r *instanceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.spendingBlocked(ctx, &resp.Diagnostics) {
		return
	}
	var plan instanceResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	createTimeout, diags := plan.Timeouts.Create(ctx, 20*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	if r.client.PlacementEnforced() && !plan.WaitForReady.ValueBool() {
		resp.Diagnostics.AddError("Placement confirmation required", "Use wait_for_ready = true so the provider can verify the provisioned VM.")
		return
	}
	// Decide once at creation. Refresh and import use the VM's actual setting.
	if (plan.InstallAgent.IsUnknown() || plan.InstallAgent.IsNull()) && plan.NetworkID.ValueInt64() > 0 {
		install, err := r.client.HasExternalRouter(ctx, plan.NetworkID.ValueInt64())
		if err != nil {
			resp.Diagnostics.AddWarning("Could not detect management agent connectivity",
				"Router lookup failed. Keeping the previous default of installing the agent. Set install_agent = false for an isolated network. "+err.Error())
			install = true
		}
		plan.InstallAgent = types.BoolValue(install)
	}
	input, resolved, err := r.createInput(ctx, plan)
	if err != nil {
		resp.Diagnostics.AddError("Resolve MTN Cloud Instance Inputs Failed", err.Error())
		return
	}
	// Record the resolved values for the inherited Optional+Computed inputs.
	plan.Group = types.StringValue(resolved.GroupName)
	plan.ResourcePool = types.StringValue(resolved.ResourcePoolName)
	plan.AvailabilityZone = optionalString(resolved.AvailabilityZone)
	resp.Diagnostics.Append(r.setComputedTags(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	instance, err := r.client.ProvisionInstance(ctx, input)
	if err != nil {
		opError(&resp.Diagnostics, "Create", "Instance", err)
		return
	}
	// Allocate state before polling. A timeout or failed build must leave
	// Terraform with an ID it can refresh or destroy.
	desired := plan
	plan.setAgentObservation(client.AgentObservation{Status: "unverified"})
	plan.FloatingIPPool = types.StringNull()
	plan.PowerState = types.StringNull()
	resp.Diagnostics.Append(plan.observeAttachments(ctx, instance)...)
	setInstanceState(&plan, instance, resolved)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() || !plan.WaitForReady.ValueBool() {
		return
	}
	ctx = r.client.WithPlacement(ctx, resolved.GroupID, resolved.CloudID, resolved.ResourcePoolID)
	instance, err = r.client.WaitForInstanceStatus(ctx, instance.ID, "running", 5*time.Second)
	if err != nil {
		resp.Diagnostics.AddError("Wait for MTN Cloud Instance Failed", err.Error())
		return
	}
	// A named pool was already requested in the provisioning payload.
	// Never allocate a second address if the first is not visible yet.
	if !desired.FloatingIPPool.IsNull() {
		if instance.ExternalIP == "" {
			resp.Diagnostics.AddError("Floating IP not confirmed", fmt.Sprintf("Instance %d is running without a confirmed public address from pool %q. Inspect its address before retrying.", instance.ID, desired.FloatingIPPool.ValueString()))
			return
		}
		plan.FloatingIPPool = desired.FloatingIPPool
		plan.ExternalIP = types.StringValue(instance.ExternalIP)
	}
	instance, err = r.applyInstanceActions(ctx, instance, plan, desired)
	if err != nil {
		opError(&resp.Diagnostics, "Configure", "Instance", err)
	}
	plan = desired
	resp.Diagnostics.Append(r.refreshAgent(ctx, &plan, instance)...)
	resp.Diagnostics.Append(plan.observeAttachments(ctx, instance)...)
	setInstanceState(&plan, instance, resolved)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *instanceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state instanceResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	readTimeout, diags := state.Timeouts.Read(ctx, 2*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	// Imports have no prior placement. Bind future reads once IDs are known.
	if !state.GroupID.IsNull() || !state.CloudID.IsNull() || !state.ResourcePoolID.IsNull() {
		ctx = r.client.WithPlacement(ctx, state.GroupID.ValueInt64(), state.CloudID.ValueInt64(), state.ResourcePoolID.ValueString())
	}
	id, ok := parseID(state.ID, "Instance", &resp.Diagnostics)
	if !ok {
		return
	}
	instance, err := r.client.GetInstance(ctx, id)
	if handleReadError(ctx, err, "Instance", &resp.State, &resp.Diagnostics) {
		return
	}
	// Placement and attachments may disappear before the resource itself.
	if !state.Name.IsNull() && client.RemovalPending(instance.Status) {
		state.Status = types.StringValue(instance.Status)
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
	resp.Diagnostics.Append(r.refreshInstance(ctx, &state, instance)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *instanceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan instanceResourceModel
	var state instanceResourceModel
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

	// An in-place edit must not bypass protection by first dropping or
	// weakening the saved policy, even when applying a previously saved plan.
	if state.protected() && !state.RecoveryProtection.Equal(plan.RecoveryProtection) {
		r.checkRecovery(ctx, state, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	ctx = r.client.WithPlacement(ctx, state.GroupID.ValueInt64(), state.CloudID.ValueInt64(), state.ResourcePoolID.ValueString())
	id, ok := parseID(state.ID, "Instance", &resp.Diagnostics)
	if !ok {
		return
	}
	resp.Diagnostics.Append(r.setComputedTags(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Resolve all group names before starting a multi-step update.
	wantedGroups := plan.groupNames(ctx)
	var groups []int64
	if !slices.Equal(wantedGroups, state.groupNames(ctx)) {
		ids, err := r.client.ResolveInstanceGroups(ctx, state.CloudID.ValueInt64(), state.ResourcePoolID.ValueString(), wantedGroups)
		if err != nil {
			opError(&resp.Diagnostics, "Resolve", "Instance Security Groups", err)
			return
		}
		groups = ids
	}
	plan.ID = state.ID
	plan.CloudID = state.CloudID
	plan.GroupID = state.GroupID
	plan.LayoutID = state.LayoutID
	plan.ResourcePoolID = state.ResourcePoolID
	plan.PlanID = state.PlanID
	if plan.attachmentsChanged(state) {
		if !plan.Plan.Equal(state.Plan) {
			resp.Diagnostics.AddError("Separate instance changes", "Add disks or interfaces separately from resizing.")
			return
		}
		before, after, d := plan.attachmentChanges(ctx, state)
		resp.Diagnostics.Append(d...)
		if resp.Diagnostics.HasError() {
			return
		}
		placement := resolvedProvisioning{
			CloudID: state.CloudID.ValueInt64(), GroupID: state.GroupID.ValueInt64(),
			GroupName: state.Group.ValueString(), ResourcePoolID: state.ResourcePoolID.ValueString(),
			ResourcePoolName: state.ResourcePool.ValueString(),
		}
		if err := r.validateInstanceNetworks(ctx, after.Networks, placement); err != nil {
			opError(&resp.Diagnostics, "Validate", "Instance Networks", err)
			return
		}
		if err := r.client.AddInstanceAttachments(ctx, id, state.PlanID.ValueInt64(), before, after); err != nil {
			opError(&resp.Diagnostics, "Add", "Instance Attachments", err)
			return
		}
	}
	if !plan.Plan.Equal(state.Plan) {
		// Resolve against this VM's actual placement, including after import.
		if state.ResourcePoolID.ValueString() == "" || state.CloudID.ValueInt64() == 0 || state.LayoutID.ValueInt64() == 0 || state.GroupID.ValueInt64() == 0 {
			resp.Diagnostics.AddError("Incomplete instance placement", "Cannot safely resize without the cloud, group, layout and project IDs. Refresh the instance first.")
			return
		}
		servicePlan, err := r.client.GetServicePlan(ctx, plan.Plan.ValueString(), state.CloudID.ValueInt64(), state.LayoutID.ValueInt64(), state.GroupID.ValueInt64(), state.ResourcePoolID.ValueString())
		if err != nil {
			opError(&resp.Diagnostics, "Resolve", "Plan", err)
			return
		}
		if servicePlan.ID != state.PlanID.ValueInt64() {
			if err := r.client.ResizeInstance(ctx, id, servicePlan.ID); err != nil {
				opError(&resp.Diagnostics, "Resize", "Instance", err)
				return
			}
			if err := r.client.WaitForInstancePlan(ctx, id, servicePlan.ID); err != nil {
				opError(&resp.Diagnostics, "Wait for resize of", "Instance", err)
				return
			}
		}
		plan.PlanID = types.Int64Value(servicePlan.ID)
	}
	if err := r.client.UpdateInstance(ctx, id, plan.metadataChanges(ctx, state)); err != nil {
		opError(&resp.Diagnostics, "Update", "Instance", err)
		return
	}
	if groups != nil {
		if err := r.client.SetInstanceSecurityGroups(ctx, id, groups); err != nil {
			opError(&resp.Diagnostics, "Update", "Instance Security Groups", err)
			return
		}
	}
	vm, err := r.client.GetInstance(ctx, id)
	if err != nil {
		opError(&resp.Diagnostics, "Read updated", "Instance", err)
		return
	}
	if vm.Status == "failed" || vm.Status == "error" {
		resp.Diagnostics.AddError("Instance update not confirmed", r.client.InstanceFailure(ctx, vm))
		return
	}
	if vm.Status == "provisioning" {
		resp.Diagnostics.AddError("Instance update not confirmed", fmt.Sprintf("Instance %d is %s. Refresh before retrying.", id, vm.Status))
		return
	}
	vm, err = r.applyInstanceActions(ctx, vm, state, plan)
	if err != nil {
		opError(&resp.Diagnostics, "Configure", "Instance", err)
		return
	}
	observed := plan
	observed.ExternalIP = types.StringValue(vm.ExternalIP)
	resp.Diagnostics.Append(r.refreshInstance(ctx, &observed, vm)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !observed.Description.Equal(plan.Description) || !observed.Environment.Equal(plan.Environment) ||
		!observed.TagsAll.Equal(plan.TagsAll) || !observed.LabelsAll.Equal(plan.LabelsAll) ||
		!slices.Equal(observed.groupNames(ctx), wantedGroups) || !observed.PlanID.Equal(plan.PlanID) || !observed.Plan.Equal(plan.Plan) {
		resp.Diagnostics.AddError("Instance update not confirmed", fmt.Sprintf("Instance %d did not report the requested settings. Refresh and review the next plan before retrying.", id))
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &observed)...)
}

func (r *instanceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state instanceResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	deleteTimeout, diags := state.Timeouts.Delete(ctx, 20*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()

	ctx = r.client.WithPlacement(ctx, state.GroupID.ValueInt64(), state.CloudID.ValueInt64(), state.ResourcePoolID.ValueString())
	id, ok := parseID(state.ID, "Instance", &resp.Diagnostics)
	if !ok {
		return
	}
	var err error
	if !state.protected() {
		err = r.client.DeleteInstanceAndWait(ctx, id)
	} else {
		policy := state.recoveryPolicy(ctx, id, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
		err = r.client.DeleteProtectedInstanceAndWait(ctx, policy, state.ResourcePoolID.ValueString())
	}
	if err != nil {
		opError(&resp.Diagnostics, "Delete", "Instance", err)
	}
}

func (r *instanceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, pathRootID(), req, resp)
}

type resolvedProvisioning struct {
	GroupName        string
	CloudID          int64
	GroupID          int64
	LayoutID         int64
	PlanID           int64
	RootVolumeBytes  int64
	ResourcePoolID   string // normalized code sent to the API
	ResourcePoolName string // value written back to state
	AvailabilityZone string
}

func (r *instanceResource) createInput(ctx context.Context, plan instanceResourceModel) (client.CreateInstanceInput, resolvedProvisioning, error) {
	id := plan.NetworkID.ValueInt64()
	if id <= 0 {
		return client.CreateInstanceInput{}, resolvedProvisioning{}, fmt.Errorf("set network_id to an active network in the selected project before creating an instance")
	}
	resolved, err := r.resolveProvisioning(ctx, plan)
	if err != nil {
		return client.CreateInstanceInput{}, resolvedProvisioning{}, err
	}
	additional, volumes, diagnostics := plan.attachments(ctx)
	if diagnostics.HasError() {
		return client.CreateInstanceInput{}, resolved, fmt.Errorf("invalid attachments: %v", diagnostics.Errors())
	}
	if err := r.validateInstanceNetworks(ctx, append([]int64{id}, additional...), resolved); err != nil {
		return client.CreateInstanceInput{}, resolved, err
	}
	ids, err := r.client.ResolveInstanceGroups(ctx, resolved.CloudID, resolved.ResourcePoolID, plan.groupNames(ctx))
	if err != nil {
		return client.CreateInstanceInput{}, resolved, err
	}
	externalID := plan.OSExternalNetworkID.ValueString()
	if !plan.FloatingIPPool.IsNull() {
		externalID, err = r.client.ProvisioningFloatingPool(ctx, resolved.CloudID, id, resolved.ResourcePoolID, plan.FloatingIPPool.ValueString())
		if err != nil {
			return client.CreateInstanceInput{}, resolved, err
		}
	}
	return client.CreateInstanceInput{
		CloudID:              resolved.CloudID,
		NetworkID:            plan.NetworkID.ValueInt64(),
		AdditionalNetworkIDs: additional,
		DataVolumes:          volumes,
		RootVolumeBytes:      resolved.RootVolumeBytes,
		SecurityGroupIDs:     ids,
		Name:                 plan.Name.ValueString(),
		Type:                 plan.Type.ValueString(),
		GroupID:              resolved.GroupID,
		LayoutID:             resolved.LayoutID,
		PlanID:               resolved.PlanID,
		ResourcePoolID:       resolved.ResourcePoolID,
		Description:          plan.Description.ValueString(),
		Environment:          plan.Environment.ValueString(),
		Labels:               mergeLabels(r.defaults.DefaultLabels, stringList(ctx, plan.Labels)),
		Tags:                 mergeTags(r.defaults.DefaultTags, stringMap(ctx, plan.Tags)),
		AvailabilityZone:     resolved.AvailabilityZone,
		OSExternalNetworkID:  externalID,
		CreateUser:           plan.CreateUser.ValueBool(),
		InstallAgent:         plan.InstallAgent.ValueBool(),
		WorkflowID:           int64Ptr(plan.WorkflowID),
		ShutdownDays:         int64Ptr(plan.ShutdownDays),
		ExpireDays:           int64Ptr(plan.ExpireDays),
		CreateBackup:         boolPtr(plan.CreateBackup),
	}, resolved, nil
}

func (r *instanceResource) resolveProvisioning(ctx context.Context, plan instanceResourceModel) (resolvedProvisioning, error) {
	groupName := firstNonEmpty(plan.Group.ValueString(), r.defaults.Group)
	if groupName == "" {
		return resolvedProvisioning{}, fmt.Errorf("`group` is required: set it on the resource or as a provider-level default")
	}
	group, instanceType, err := resolveGroupAndInstanceType(ctx, r.client, groupName, plan.Type.ValueString())
	if err != nil {
		return resolvedProvisioning{}, err
	}
	if err := r.checkProvisioningCloud(group); err != nil {
		return resolvedProvisioning{}, err
	}
	if instanceType.DefaultLayoutID == nil {
		return resolvedProvisioning{}, fmt.Errorf("instance type %q has no default layout ID", instanceType.Code)
	}
	pool, err := r.resolveResourcePool(ctx, plan, group)
	if err != nil {
		return resolvedProvisioning{}, err
	}

	poolCode := pool.ProvisioningCode()
	planResult, err := r.client.GetServicePlan(ctx, plan.Plan.ValueString(), group.CloudIDs[0], *instanceType.DefaultLayoutID, group.ID, poolCode)
	if err != nil {
		return resolvedProvisioning{}, err
	}

	var rootBytes int64
	if planResult.MaxStorage != nil {
		rootBytes = *planResult.MaxStorage
	}
	return resolvedProvisioning{
		RootVolumeBytes:  rootBytes,
		GroupName:        groupName,
		CloudID:          group.CloudIDs[0],
		GroupID:          group.ID,
		LayoutID:         *instanceType.DefaultLayoutID,
		PlanID:           planResult.ID,
		ResourcePoolID:   poolCode,
		ResourcePoolName: firstNonEmpty(plan.ResourcePool.ValueString(), r.defaults.ResourcePool, pool.Name, pool.Code),
		AvailabilityZone: firstNonEmpty(plan.AvailabilityZone.ValueString(), r.defaults.AvailabilityZone),
	}, nil
}

// resolveResourcePool honours an explicit pool (resource or provider default),
// and otherwise auto-selects when the group exposes exactly one pool.
func (r *instanceResource) resolveResourcePool(ctx context.Context, plan instanceResourceModel, group *client.Group) (*client.ResourcePool, error) {
	if name := firstNonEmpty(plan.ResourcePool.ValueString(), r.defaults.ResourcePool); name != "" {
		return r.client.GetResourcePool(ctx, name, group)
	}
	pools, err := r.client.ListResourcePools(ctx, group.CloudIDs[0], group.ID)
	if err != nil {
		return nil, err
	}
	switch len(pools) {
	case 0:
		return nil, fmt.Errorf("group %q has no resource pools; set `resource_pool`", group.Name)
	case 1:
		return &pools[0], nil
	default:
		names := make([]string, 0, len(pools))
		for _, pool := range pools {
			names = append(names, pool.Name)
		}
		return nil, fmt.Errorf(
			"group %q has %d resource pools; set `resource_pool` (or the provider default) to one of: %s",
			group.Name, len(pools), strings.Join(names, ", "),
		)
	}
}

func setInstanceState(data *instanceResourceModel, instance *client.Instance, resolved resolvedProvisioning) {
	data.CloudID = types.Int64Value(resolved.CloudID)
	data.GroupID = types.Int64Value(resolved.GroupID)
	data.LayoutID = types.Int64Value(resolved.LayoutID)
	data.PlanID = types.Int64Value(resolved.PlanID)
	data.ResourcePoolID = types.StringValue(resolved.ResourcePoolID)
	setInstanceObservedState(data, instance)
}

func setInstanceObservedState(data *instanceResourceModel, instance *client.Instance) {
	data.ID = types.StringValue(strconv.FormatInt(instance.ID, 10))
	if instance.NetworkID > 0 {
		data.NetworkID = types.Int64Value(instance.NetworkID)
	} else if data.NetworkID.IsUnknown() {
		data.NetworkID = types.Int64Null()
	}
	data.Status = types.StringValue(instance.Status)
	data.PrimaryIP = types.StringValue(firstNonEmpty(instance.IPAddress, instance.ExternalIP))
	data.ExternalIP = types.StringValue(instance.ExternalIP)
}

// setComputedTags fills labels_all / tags_all with the effective values
// (provider defaults merged with the resource's own labels/tags).
func (r *instanceResource) setComputedTags(ctx context.Context, data *instanceResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	labels := mergeLabels(r.defaults.DefaultLabels, stringList(ctx, data.Labels))
	tags := mergeTags(r.defaults.DefaultTags, stringMap(ctx, data.Tags))

	labelsAll, d := types.ListValueFrom(ctx, types.StringType, labels)
	diags.Append(d...)
	tagsAll, d := types.MapValueFrom(ctx, types.StringType, tags)
	diags.Append(d...)

	data.LabelsAll = labelsAll
	data.TagsAll = tagsAll
	return diags
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func (r *instanceResource) validateInstanceNetworks(ctx context.Context, ids []int64, resolved resolvedProvisioning) error {
	for _, id := range ids {
		network, err := r.client.GetNetwork(ctx, id)
		if err != nil {
			return err
		}
		if network.Zone.ID != resolved.CloudID || network.Group.ID != resolved.GroupID || fmt.Sprintf("pool-%d", network.ZonePool.ID) != resolved.ResourcePoolID {
			return fmt.Errorf("network %d must belong to group %q, cloud %d and project %q", id, resolved.GroupName, resolved.CloudID, resolved.ResourcePoolName)
		}
		if network.Active != nil && !*network.Active {
			return fmt.Errorf("network %d is inactive", id)
		}
	}
	return nil
}
