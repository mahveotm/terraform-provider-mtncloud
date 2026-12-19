package client

import (
	"context"
	"fmt"
	"slices"
)

// DrillScope binds a recovery drill to the observed VM and its complete disk set.
type DrillScope struct {
	ConsoleOrigin                              string
	TenantID, ProjectID, InstanceID, NetworkID int64
	VolumeIDs                                  []int64
}

// InspectDrillVM checks one side of a drill against the caller-visible topology.
// An external gateway can provide agent access. Its traffic policy is not observable here.
func (c *Client) InspectDrillVM(ctx context.Context, tenant, project, instance, network int64) (*DrillScope, error) {
	if project <= 0 || instance <= 0 || network <= 0 {
		return nil, fmt.Errorf("drill requires positive project, instance and network IDs")
	}
	scoped, err := c.reviewTenant(ctx, tenant)
	if err != nil {
		return nil, err
	}
	origin, err := placementOrigin(scoped.baseURL)
	if err != nil {
		return nil, err
	}
	var disks recoveryInventory
	vm, err := scoped.reviewInstance(ctx, instance, project, &disks)
	if err != nil {
		return nil, err
	}
	if vm.Status != "running" || len(vm.Containers) != 1 || vm.Containers[0] <= 0 ||
		len(disks.ContainerDetails) != 1 || disks.ContainerDetails[0].ID != vm.Containers[0] || vm.server.ID <= 0 {
		return nil, fmt.Errorf("drill requires a running single-workload VM")
	}
	var ids []int64
	for _, v := range disks.Volumes {
		ids = append(ids, v.ID)
	}
	slices.Sort(ids)
	if len(slices.Compact(ids)) != len(ids) || !disks.covers(ids) {
		return nil, fmt.Errorf("cannot verify drill VM root and data disks")
	}
	var exposure InstanceExposure
	exposure.addresses(vm)
	secondary := func(nic instanceInterface) bool { return nic.Primary != nil && !bool(*nic.Primary) }
	if exposure.HasPublicIP || len(exposure.Unresolved) != 0 || vm.NetworkID != network ||
		len(vm.AdditionalNetworkIDs) != 0 || len(vm.server.Interfaces) != 1 ||
		secondary(vm.server.Interfaces[0]) || slices.ContainsFunc(vm.Interfaces, secondary) {
		return nil, fmt.Errorf("drill VM must have one verified private interface on the selected network")
	}
	n, err := scoped.GetNetwork(ctx, network)
	if err != nil {
		return nil, fmt.Errorf("cannot verify drill network (%s)", optionalReadIssue(err))
	}
	if n.ZonePool.ID != project || n.Zone.ID != vm.Cloud.ID || n.Visibility != "private" ||
		n.AssignPublicIP == nil || bool(*n.AssignPublicIP) || n.Active != nil && !bool(*n.Active) || n.Labels == nil || len(PeeringLabels(n.Labels)) != 0 {
		return nil, fmt.Errorf("drill requires an unpeered private network in the VM project and cloud with public assignment disabled")
	}
	if err := scoped.checkDrillNetwork(ctx, instance, n); err != nil {
		return nil, err
	}
	return &DrillScope{ConsoleOrigin: origin, TenantID: tenant, ProjectID: project, InstanceID: instance, NetworkID: network, VolumeIDs: ids}, nil
}

// Inventory rows can omit interfaces. Check the details before concluding
// that this VM is the only member and no router connects another private network.
func (c *Client) checkDrillNetwork(ctx context.Context, instance int64, network *Network) error {
	ids, err := c.placementIDs(ctx, "/instances", "instances")
	if err != nil {
		return err
	}
	if !slices.Contains(ids, instance) {
		return fmt.Errorf("drill VM missing from instance inventory")
	}
	for _, id := range ids {
		if id == instance {
			continue
		}
		d, err := getByID[InstanceDetail](c, ctx, fmt.Sprintf("/instances/%d", id), "instance")
		if err != nil {
			return fmt.Errorf("cannot verify drill network membership (%s)", optionalReadIssue(err))
		}
		vm, err := d.checkedInstance(id, true)
		if err != nil || vm.incompleteInterfaces || vm.multipleServers || vm.NetworkID <= 0 {
			return fmt.Errorf("cannot verify all visible VM interfaces")
		}
		if vm.NetworkID == network.ID || slices.Contains(vm.AdditionalNetworkIDs, network.ID) {
			return fmt.Errorf("another VM shares the drill network")
		}
	}
	ids, err = c.placementIDs(ctx, "/networks/routers", "networkRouters")
	if err != nil {
		return err
	}
	gateway := false
	for _, id := range ids {
		r, err := c.GetRouter(ctx, id)
		if err != nil || r.Interfaces == nil || slices.ContainsFunc(r.Interfaces, func(i RouterInterface) bool { return i.Network.ID <= 0 }) {
			return fmt.Errorf("cannot verify all visible router interfaces")
		}
		if r.ExternalNetwork.ID == network.ID {
			return fmt.Errorf("drill network is a router gateway")
		}
		internal := r.InternalNetworkIDs()
		if !slices.Contains(internal, network.ID) {
			continue
		}
		if gateway || len(internal) != 1 || r.ExternalNetwork.ID <= 0 || r.Zone.ID != 0 && r.Zone.ID != network.Zone.ID {
			return fmt.Errorf("drill network allows at most one dedicated external gateway")
		}
		gateway = true
	}
	return nil
}
