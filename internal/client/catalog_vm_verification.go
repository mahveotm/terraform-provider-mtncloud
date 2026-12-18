package client

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// CatalogVMVerification describes a read-only observation, never ownership
// or database connectivity. An issue blocks creation but only warns on read.
type CatalogVMVerification struct {
	Owned      bool
	Status     string
	Issue      error
	InstanceID int64
}

func (c *Client) VerifyCatalogVM(ctx context.Context, item *CatalogOrder, name string, networkID int64) CatalogVMVerification {
	return c.catalogVMResult(ctx, item, c.inspectCatalog(ctx, item, true), name, networkID)
}

// The caller's create deadline covers both the workflow and delayed VM
// visibility. Poll an explicit instance reference only, never a name match.
func (c *Client) WaitForCatalogVM(ctx context.Context, id int64, name string, networkID int64) (*CatalogOrder, CatalogVMVerification) {
	check, err := c.waitCatalog(ctx, id, nil)
	if err != nil && check.evidence.failure == nil {
		return check.item, CatalogVMVerification{Status: "unverified", Issue: err}
	}
	for {
		result := c.catalogVMResult(ctx, check.item, check.evidence, name, networkID)
		if result.Status != "pending" {
			return check.item, result
		}
		select {
		case <-ctx.Done():
			return check.item, CatalogVMVerification{Status: "unverified", Issue: fmt.Errorf("catalog item %d did not reach a verified running VM before the wait ended (%w). Check inventory before retrying", id, ctx.Err())}
		case <-time.After(3 * time.Second):
		}
	}
}

func (c *Client) catalogVMResult(ctx context.Context, item *CatalogOrder, evidence catalogEvidence, name string, networkID int64) CatalogVMVerification {
	if evidence.failure != nil {
		return CatalogVMVerification{Status: "failed", Issue: evidence.failure}
	}
	issue := func(status, reason string) CatalogVMVerification {
		return CatalogVMVerification{Status: status, Issue: fmt.Errorf("catalog item %d: %s. Check Catalog > Inventory and Instances before retrying", item.ID, reason)}
	}
	if item.Execution == nil || item.Execution.ID == nil || *item.Execution.ID <= 0 {
		return issue("unverified", "no workflow execution ID is available")
	}
	if !catalogComplete(item.Execution.Status) {
		return issue("pending", "workflow completion has not been confirmed")
	}
	if evidence.unavailable {
		return issue("unverified", "execution details are unavailable or do not match the receipt")
	}
	if evidence.instanceID <= 0 {
		return issue("unverified", "the workflow did not identify a unique VM")
	}
	vm, err := c.GetInstance(ctx, evidence.instanceID)
	if IsNotFound(err) {
		return issue("pending", "the referenced VM is not visible")
	}
	if err != nil {
		return issue("unverified", "the referenced VM cannot be read")
	}
	if vm.ID != evidence.instanceID || name != "" && !strings.EqualFold(name, vm.Name) || networkID > 0 && vm.NetworkID > 0 && networkID != vm.NetworkID {
		return issue("unverified", "the referenced VM does not match the requested name or network")
	}
	if failedStatus(vm.Status) {
		return issue("failed", "the referenced VM reports a failure")
	}
	if RemovalPending(vm.Status) {
		return issue("unverified", "the referenced VM is being removed")
	}
	if !strings.EqualFold(vm.Status, "running") {
		return issue("pending", "the referenced VM is not running")
	}
	if vm.NetworkID <= 0 {
		return issue("unverified", "the VM has no verifiable primary network")
	}
	net, err := c.GetNetwork(ctx, vm.NetworkID)
	if err != nil || !matchesVMPlacement(vm, net) {
		return issue("unverified", "VM and network project placement could not be confirmed")
	}
	return CatalogVMVerification{Status: "running", InstanceID: vm.ID, Owned: evidence.processVM == vm.ID}
}

// Delete only the VM explicitly confirmed by the operator and linked by the
// structured process record. Log output alone cannot authorize deletion.
func (c *Client) DeleteCatalogVM(ctx context.Context, item *CatalogOrder, execution, target int64, name string, network int64) error {
	if target <= 0 || execution <= 0 || network <= 0 || name == "" || item.Execution == nil || item.Execution.ID == nil || *item.Execution.ID != execution || !catalogComplete(item.Execution.Status) {
		return fmt.Errorf("missing or changed creation receipt")
	}
	e := c.inspectCatalog(ctx, item, true)
	if e.failure != nil || e.unavailable || e.instanceID != target || e.processVM != target {
		return fmt.Errorf("execution cannot establish ownership of the confirmed VM")
	}
	vm, err := c.GetInstance(ctx, target)
	if IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if vm.ID != target || vm.multipleServers || len(vm.Containers) != 1 || vm.Name != name || vm.NetworkID != network {
		return fmt.Errorf("VM identity, placement or server count changed")
	}
	if !RemovalPending(vm.Status) && c.catalogVMResult(ctx, item, e, name, network).InstanceID != target {
		return fmt.Errorf("VM not verified running in its original network")
	}
	return c.DeleteInstanceAndWait(ctx, target)
}

// A VM must agree with its primary network on both cloud and project.
func matchesVMPlacement(vm *Instance, net *Network) bool {
	return net.ZonePool.ID > 0 && net.Zone.ID > 0 && vm.Cloud.ID == net.Zone.ID &&
		NormalizeResourcePoolID(fmt.Sprint(vm.Config.ResourcePoolID)) == fmt.Sprintf("pool-%d", net.ZonePool.ID)
}
