package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

// Neither instance nor network creation accepts a cloud ID. With enforcement
// enabled, the order of a group's clouds must never decide the destination.
func (b *resourceBase) checkProvisioningCloud(group *client.Group) error {
	if len(group.CloudIDs) == 0 {
		return fmt.Errorf("group %q has no cloud IDs", group.Name)
	}
	if b.client.PlacementEnforced() && (len(group.CloudIDs) != 1 || group.CloudIDs[0] <= 0 ||
		len(group.Zones) > 0 && (len(group.Zones) != 1 || group.Zones[0].ID != group.CloudIDs[0])) {
		return fmt.Errorf("placement requires one unambiguous cloud in group %q", group.Name)
	}
	return nil
}

func (r *storageBucketResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || r.client == nil || !r.client.PlacementEnforced() {
		return
	}
	var plan storageBucketResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || plan.Endpoint.IsUnknown() || plan.StorageServer.IsUnknown() {
		return
	}
	if !req.State.Raw.IsNull() {
		var prior storageBucketResourceModel
		resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
		if resp.Diagnostics.HasError() {
			return
		}
		ctx = r.client.WithStorageOrigin(ctx, prior.Endpoint.ValueString())
	}
	if err := r.client.CheckStoragePlacement(ctx, plan.Endpoint.ValueString(), int64Ptr(plan.StorageServer)); err != nil {
		opError(&resp.Diagnostics, "Plan", "Storage Placement", err)
	}
}

func (r *networkResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || r.client == nil || !r.client.PlacementEnforced() {
		return
	}
	replace := !req.State.Raw.IsNull()
	if replace {
		var plan, prior networkResourceModel
		resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
		resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if len(resp.RequiresReplace) == 0 && plan.Group.Equal(prior.Group) && plan.ResourcePool.Equal(prior.ResourcePool) && plan.Type.Equal(prior.Type) {
			if plan.CIDR.ValueString() != "" && !plan.CIDR.Equal(prior.CIDR) {
				resp.Diagnostics.AddError("Network CIDR change blocked", "A placement policy prohibits changing the CIDR of an existing network.")
			}
			return // An existing network can be approved by ID alone.
		}
	}
	// A fresh allocation uses configured inputs and provider defaults, not
	// Optional+Computed values carried over from the old object.
	var config networkResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if config.Group.IsUnknown() || config.ResourcePool.IsUnknown() || config.CIDR.IsUnknown() {
		if replace {
			resp.Diagnostics.AddError("Unknown network placement", "Resolve group, resource_pool and cidr before replacing a network under a placement policy.")
		}
		return
	}
	scope, err := r.resolveNetwork(ctx, networkResourceModel{Group: config.Group, ResourcePool: config.ResourcePool})
	if err == nil {
		err = r.client.CheckNetworkPlacement(ctx, r.networkInput(ctx, config, scope))
	}
	if err != nil {
		opError(&resp.Diagnostics, "Plan", "Network Placement", err)
	}
}

// Terraform Framework does not pass attribute-level RequiresReplace paths to
// resource ModifyPlan. Check those fields before a destroy-first replacement.
func (m instanceResourceModel) replacesInstance(old instanceResourceModel) bool {
	return !m.Name.Equal(old.Name) || !m.Group.Equal(old.Group) || !m.Type.Equal(old.Type) ||
		!m.ResourcePool.Equal(old.ResourcePool) || !m.AvailabilityZone.Equal(old.AvailabilityZone) ||
		!m.NetworkID.Equal(old.NetworkID) || !m.OSExternalNetworkID.Equal(old.OSExternalNetworkID) ||
		!m.InstallAgent.Equal(old.InstallAgent) || !m.CreateUser.Equal(old.CreateUser) ||
		!m.WorkflowID.Equal(old.WorkflowID) || !m.ShutdownDays.Equal(old.ShutdownDays) ||
		!m.ExpireDays.Equal(old.ExpireDays) || !m.CreateBackup.Equal(old.CreateBackup)
}

func (r *instanceResource) checkInstancePlacement(ctx context.Context, config, plan, prior instanceResourceModel, create, replace bool) error {
	if !config.FloatingIPPool.IsNull() || !config.OSExternalNetworkID.IsNull() || !config.WorkflowID.IsNull() || config.CreateBackup.ValueBool() {
		return fmt.Errorf("placement cannot verify floating_ip_pool, os_external_network_id, workflow_id or create_backup = true")
	}
	if !config.WaitForReady.IsNull() && !config.WaitForReady.IsUnknown() && !config.WaitForReady.ValueBool() {
		return fmt.Errorf("placement verification requires wait_for_ready = true")
	}
	target := config
	if !create && !replace {
		if plan.AdditionalNetworkIDs.Equal(prior.AdditionalNetworkIDs) {
			return nil
		}
		target = plan
	}
	if replace && (target.Group.IsUnknown() || target.ResourcePool.IsUnknown() || target.NetworkID.IsUnknown() ||
		target.AdditionalNetworkIDs.IsUnknown() || target.WaitForReady.IsUnknown() || target.CreateBackup.IsUnknown()) {
		return fmt.Errorf("resolve placement, readiness and backup settings before replacing the instance")
	}
	if !target.NetworkID.IsUnknown() && target.NetworkID.ValueInt64() <= 0 {
		return fmt.Errorf("set network_id for the instance's primary interface")
	}
	ids, d := target.additionalNetworks()
	if d.HasError() {
		return fmt.Errorf("invalid additional_network_ids: %v", d.Errors())
	}
	if replace && len(ids) != len(target.AdditionalNetworkIDs.Elements()) {
		return fmt.Errorf("resolve all additional_network_ids before replacing the instance")
	}
	if !target.NetworkID.IsUnknown() {
		ids = append([]int64{target.NetworkID.ValueInt64()}, ids...)
	}
	if len(ids) == 0 || target.Group.IsUnknown() || target.ResourcePool.IsUnknown() {
		return nil // A dependency may create the network in this apply.
	}
	if !create && !replace {
		return r.validateInstanceNetworks(ctx, ids, resolvedProvisioning{
			GroupName: prior.Group.ValueString(), GroupID: prior.GroupID.ValueInt64(), CloudID: prior.CloudID.ValueInt64(),
			ResourcePoolName: prior.ResourcePool.ValueString(), ResourcePoolID: prior.ResourcePoolID.ValueString(),
		})
	}
	group, err := r.client.GetGroupByName(ctx, firstNonEmpty(target.Group.ValueString(), r.defaults.Group))
	if err != nil {
		return err
	}
	if err := r.checkProvisioningCloud(group); err != nil {
		return err
	}
	pool, err := r.resolveResourcePool(ctx, target, group)
	if err != nil {
		return err
	}
	return r.validateInstanceNetworks(ctx, ids, resolvedProvisioning{
		GroupName: group.Name, GroupID: group.ID, CloudID: group.CloudIDs[0],
		ResourcePoolName: pool.Name, ResourcePoolID: pool.ProvisioningCode(),
	})
}
