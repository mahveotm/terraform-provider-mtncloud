package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

var volumeType = types.ObjectType{AttrTypes: map[string]attr.Type{"name": types.StringType, "size_gb": types.Int64Type}}

type volumeModel struct {
	Name types.String `tfsdk:"name"`
	Size types.Int64  `tfsdk:"size_gb"`
}

// Reject unsafe edits before issuing any calls. A resize with an incomplete
// volume list can discard disks, including disks added outside Terraform.
func (r *instanceResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if r.checkSpendingPlan(ctx, req, resp) {
		return
	}
	var plan, state, config instanceResourceModel
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	if req.Plan.Raw.IsNull() {
		if state.protected() && !client.RemovalPending(state.Status.ValueString()) {
			r.checkRecovery(ctx, state, &resp.Diagnostics)
		}
		return
	}
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Older imports can omit creation settings. A null value cannot
	// distinguish an import from a VM created with platform defaults.
	if !req.State.Raw.IsNull() {
		check := func(name string, prior, configured attr.Value) {
			if prior.IsNull() && !configured.IsNull() {
				resp.Diagnostics.AddAttributeError(path.Root(name), "Unrecorded setting would replace the instance",
					fmt.Sprintf("Terraform has no recorded %s value for this VM. Omit %s to keep the VM and verify the setting in MTN Cloud. To provision a new VM with this setting, use a separate resource.", name, name))
			}
		}
		check("create_backup", state.CreateBackup, config.CreateBackup)
		check("shutdown_days", state.ShutdownDays, config.ShutdownDays)
		check("expire_days", state.ExpireDays, config.ExpireDays)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	if !config.WaitForReady.IsNull() && !config.WaitForReady.IsUnknown() && !config.WaitForReady.ValueBool() && (!config.PowerState.IsNull() || !config.FloatingIPPool.IsNull()) {
		resp.Diagnostics.AddError("Instance readiness required", "Set wait_for_ready to true to manage power_state or floating_ip_pool.")
	}
	if !config.FloatingIPPool.IsNull() && !config.OSExternalNetworkID.IsNull() {
		resp.Diagnostics.AddError("Conflicting public address options", "Use only one of floating_ip_pool and os_external_network_id.")
	}
	if !req.State.Raw.IsNull() && plan.Group.Equal(state.Group) {
		r.checkProjectChange(ctx, state.ResourcePool, plan.ResourcePool, state.CloudID.ValueInt64(), state.GroupID.ValueInt64(), state.ResourcePoolID.ValueString(), &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	replace := len(resp.RequiresReplace) > 0
	if !req.State.Raw.IsNull() && (state.protected() || plan.protected()) {
		replace = replace || plan.replacesInstance(state)
		changed := !plan.RecoveryProtection.Equal(state.RecoveryProtection)
		if replace && changed {
			resp.Diagnostics.AddError("Separate recovery protection changes", "Apply recovery_protection changes separately before replacing this instance.")
			return
		}
		if state.protected() && (changed || replace && !client.RemovalPending(state.Status.ValueString())) {
			r.checkRecovery(ctx, state, &resp.Diagnostics)
		}
	}
	if !resp.Diagnostics.HasError() && r.client != nil && r.client.PlacementEnforced() {
		create := req.State.Raw.IsNull()
		replace = replace || (!create && plan.replacesInstance(state))
		if err := r.checkInstancePlacement(ctx, config, plan, state, create, replace); err != nil {
			opError(&resp.Diagnostics, "Plan", "Instance Placement", err)
			return
		}
	}
	if req.State.Raw.IsNull() {
		if config.NetworkID.IsNull() {
			resp.Diagnostics.AddError("Missing network_id", "Select an active network in the target project for this new instance.")
		}
		_, _, d := plan.attachments(ctx)
		resp.Diagnostics.Append(d...)
		return
	}
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.attachmentsChanged(state) {
		if !plan.Plan.Equal(state.Plan) || replace {
			resp.Diagnostics.AddError("Separate instance changes", "Add disks or interfaces separately from resizing or replacing the instance.")
		}
		_, _, d := plan.attachmentChanges(ctx, state)
		resp.Diagnostics.Append(d...)
	}
	if len(state.DataVolumes.Elements()) > 0 && (!plan.Plan.Equal(state.Plan) || replace) {
		resp.Diagnostics.AddError("Instance has attached data disks", "Resizing or replacing this instance could remove data disks. Back up and migrate the disks before continuing.")
	}
	if !plan.FloatingIPPool.IsUnknown() && !plan.FloatingIPPool.IsNull() && !state.FloatingIPPool.IsNull() && !plan.FloatingIPPool.Equal(state.FloatingIPPool) {
		resp.Diagnostics.AddError("Floating IP already managed", "Remove floating_ip_pool and apply to detach the address before requesting a different pool. Check whether the project still holds the previous address.")
	}
}

func (m instanceResourceModel) additionalNetworks() ([]int64, diag.Diagnostics) {
	var ids []int64
	var diags diag.Diagnostics
	for _, value := range m.AdditionalNetworkIDs.Elements() {
		if value.IsUnknown() {
			continue
		}
		id := value.(types.Int64).ValueInt64()
		if id <= 0 || id == m.NetworkID.ValueInt64() {
			diags.AddError("Invalid secondary interface", "Each additional network ID must be positive and different from network_id.")
		}
		ids = append(ids, id)
	}
	return ids, diags
}

func (m instanceResourceModel) attachments(ctx context.Context) ([]int64, []client.InstanceVolume, diag.Diagnostics) {
	ids, diags := m.additionalNetworks()
	var disks []client.InstanceVolume
	seen := map[string]bool{"root": true}
	for _, value := range m.DataVolumes.Elements() {
		if value.IsUnknown() {
			continue
		}
		if value.IsNull() {
			diags.AddError("Invalid data disk", "A data disk cannot be null.")
			continue
		}
		var disk volumeModel
		diags.Append(value.(types.Object).As(ctx, &disk, basetypes.ObjectAsOptions{})...)
		if disk.Name.IsUnknown() || disk.Size.IsUnknown() {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(disk.Name.ValueString()))
		if name == "" || seen[name] || disk.Size.ValueInt64() < 1 {
			diags.AddError("Invalid data disk", "Use unique, non-empty disk names other than root and sizes of at least 1 GiB.")
		}
		seen[name] = true
		disks = append(disks, client.InstanceVolume{Name: disk.Name.ValueString(), SizeGB: disk.Size.ValueInt64()})
	}
	return ids, disks, diags
}

func (m *instanceResourceModel) observeAttachments(ctx context.Context, vm *client.Instance) diag.Diagnostics {
	var diags diag.Diagnostics
	if vm.AdditionalNetworkIDs != nil || m.AdditionalNetworkIDs.IsUnknown() {
		ids, d := types.SetValueFrom(ctx, types.Int64Type, vm.AdditionalNetworkIDs)
		diags.Append(d...)
		m.AdditionalNetworkIDs = ids
	}
	if vm.DataVolumes != nil || m.DataVolumes.IsUnknown() {
		var disks []volumeModel
		if vm.DataVolumes != nil {
			disks = make([]volumeModel, len(vm.DataVolumes))
		}
		for i, v := range vm.DataVolumes {
			disks[i] = volumeModel{Name: types.StringValue(v.Name), Size: types.Int64Value(v.SizeGB)}
		}
		volumes, d := types.SetValueFrom(ctx, volumeType, disks)
		diags.Append(d...)
		m.DataVolumes = volumes
	}
	return diags
}

func (r *instanceResource) applyInstanceActions(ctx context.Context, vm *client.Instance, state, plan instanceResourceModel) (*client.Instance, error) {
	if !state.FloatingIPPool.IsNull() && state.ExternalIP.ValueString() != vm.ExternalIP {
		return vm, fmt.Errorf("external address changed on instance %d, refresh before retrying", vm.ID)
	}
	if !plan.FloatingIPPool.Equal(state.FloatingIPPool) {
		var previous string
		if !state.FloatingIPPool.IsNull() {
			previous = state.ExternalIP.ValueString()
		}
		got, err := r.client.SetFloatingIP(ctx, vm, previous, plan.FloatingIPPool.ValueString())
		if err != nil {
			return vm, fmt.Errorf("managing floating IP: %w", err)
		}
		vm = got
	}
	if target := plan.PowerState.ValueString(); target != "" && target != vm.PowerState() {
		got, err := r.client.SetInstancePower(ctx, vm, target)
		if err != nil {
			return vm, fmt.Errorf("setting power state: %w", err)
		}
		vm = got
	}
	return vm, nil
}

func (m instanceResourceModel) attachmentsChanged(state instanceResourceModel) bool {
	changed := func(planned, prior types.Set) bool {
		if planned.IsUnknown() || planned.IsNull() || planned.Equal(prior) {
			return false
		}
		return len(planned.Elements()) > 0 || len(prior.Elements()) > 0
	}
	return changed(m.AdditionalNetworkIDs, state.AdditionalNetworkIDs) || changed(m.DataVolumes, state.DataVolumes)
}

func (m instanceResourceModel) attachmentChanges(ctx context.Context, state instanceResourceModel) (client.InstanceAttachments, client.InstanceAttachments, diag.Diagnostics) {
	oldIDs, oldDisks, d := state.attachments(ctx)
	ids, disks, dd := m.attachments(ctx)
	d.Append(dd...)
	// During planning Terraform may know only part of either set.
	// Defer membership checks for partial sets until apply.
	if len(ids) == len(m.AdditionalNetworkIDs.Elements()) && !m.AdditionalNetworkIDs.IsUnknown() && !m.AdditionalNetworkIDs.IsNull() {
		for _, id := range oldIDs {
			if !slices.Contains(ids, id) {
				d.AddError("Cannot detach secondary interface", "Keep existing interfaces when adding networks.")
				break
			}
		}
	}
	if len(disks) == len(m.DataVolumes.Elements()) && !m.DataVolumes.IsUnknown() && !m.DataVolumes.IsNull() {
		for _, disk := range oldDisks {
			if !slices.Contains(disks, disk) {
				d.AddError("Cannot remove or change data disk", "Keep existing disk names and sizes when adding disks.")
				break
			}
		}
	}
	return client.InstanceAttachments{Primary: state.NetworkID.ValueInt64(), Networks: oldIDs, Disks: oldDisks}, client.InstanceAttachments{Primary: m.NetworkID.ValueInt64(), Networks: ids, Disks: disks}, d
}
