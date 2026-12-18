package client

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// AppSummary deliberately excludes owner details, configuration and task output.
type AppSummary struct {
	ID           int64
	Name, Status string
	Instances    []ObjectRef
}

func (c *Client) ListApps(ctx context.Context) ([]AppSummary, error) {
	apps, err := listInventory(c, ctx, "/apps", "apps", func(a *AppSummary) int64 { return a.ID })
	slices.SortFunc(apps, func(a, b AppSummary) int { return cmp.Compare(a.ID, b.ID) })
	return apps, err
}

type appDetail struct {
	AppSummary
	AppTiers []struct {
		Tier         ObjectRef
		AppInstances []struct{ Instance ObjectRef }
	}
}

// MTN can expose flat instance references or nested tier membership. Never
// silently discard a member when both representations are present.
func (a *appDetail) membership() (map[int64]string, error) {
	if a.AppTiers == nil && a.Instances == nil {
		return nil, fmt.Errorf("application membership unavailable")
	}
	members := map[int64]string{}
	for _, t := range a.AppTiers {
		if t.AppInstances == nil {
			return nil, fmt.Errorf("application tier membership unavailable")
		}
		for _, ref := range t.AppInstances {
			id := ref.Instance.ID
			if _, exists := members[id]; id <= 0 || exists {
				return nil, fmt.Errorf("invalid or repeated application tier member")
			}
			members[id] = t.Tier.Name
		}
	}
	if a.Instances != nil {
		flat := map[int64]bool{}
		for _, v := range a.Instances {
			if v.ID <= 0 || flat[v.ID] {
				return nil, fmt.Errorf("invalid or repeated application instance")
			}
			flat[v.ID] = true
			if a.AppTiers == nil {
				members[v.ID] = ""
			}
			if _, ok := members[v.ID]; !ok {
				return nil, fmt.Errorf("application membership disagrees with tiers")
			}
		}
		if len(flat) != len(members) {
			return nil, fmt.Errorf("application membership disagrees with tiers")
		}
	}
	return members, nil
}

// AppReference pins an application by ID or by a catalog workflow. The caller
// can supply a prior snapshot to detect additions and missing members.
type AppReference struct {
	ID, OrderID, ExecutionID, NetworkID int64
	ExpectedIDs                         []int64
}

type AppMember struct {
	ID, NetworkID int64
	Tier, Status  string
}

type AppObservation struct {
	ID, ExecutionID        int64
	Name, Status, Delivery string
	Members                []AppMember
	Added, Missing         []int64
}

// A matching process.appId correlates an application with a receipt. It
// cannot show which VMs the workflow created. Neither a name nor membership
// alone grants authority to remove an application or its members.
func (c *Client) appLink(ctx context.Context, ref AppReference) (int64, int64, error) {
	if ref.OrderID == 0 {
		if ref.ID <= 0 || ref.ExecutionID != 0 {
			return 0, 0, fmt.Errorf("provide an application ID or a catalog order ID. An execution ID requires an order")
		}
		return ref.ID, 0, nil
	}
	item, err := c.GetCatalogOrder(ctx, ref.OrderID)
	if err != nil {
		return 0, 0, err
	}
	return catalogAppLink(ref, item, c.inspectCatalog(ctx, item, true))
}

func catalogAppLink(ref AppReference, item *CatalogOrder, e catalogEvidence) (int64, int64, error) {
	if e.failure != nil {
		return 0, 0, e.failure
	}
	if e.processApp <= 0 || item.Execution == nil || item.Execution.ID == nil || !catalogComplete(item.Execution.Status) {
		return 0, 0, fmt.Errorf("catalog receipt has no confirmed application link. Check execution details and partial resources before retrying")
	}
	execution := *item.Execution.ID
	if ref.ExecutionID != 0 && execution != ref.ExecutionID || ref.ID != 0 && e.processApp != ref.ID {
		return 0, 0, fmt.Errorf("catalog execution or application differs from the supplied reference")
	}
	return e.processApp, execution, nil
}

func (c *Client) ObserveApp(ctx context.Context, ref AppReference) (*AppObservation, error) {
	id, execution, err := c.appLink(ctx, ref)
	if err != nil {
		return nil, err
	}
	return c.readApp(ctx, ref, id, execution)
}

func (c *Client) readApp(ctx context.Context, ref AppReference, id, execution int64) (*AppObservation, error) {
	a, err := getByID[appDetail](c, ctx, fmt.Sprintf("/apps/%d", id), "app")
	if err != nil {
		return nil, err
	}
	if a.ID != id {
		return nil, fmt.Errorf("application response does not match ID %d", id)
	}
	tiers, err := a.membership()
	if err != nil {
		return nil, err
	}
	out := &AppObservation{ID: id, ExecutionID: execution, Name: a.Name, Status: a.Status}
	ids := make([]int64, 0, len(tiers))
	for k := range tiers {
		ids = append(ids, k)
	}
	slices.Sort(ids)
	if ref.ExpectedIDs != nil {
		for _, v := range ref.ExpectedIDs {
			if v <= 0 {
				return nil, fmt.Errorf("expected instance IDs must be positive")
			}
			if _, ok := tiers[v]; !ok {
				out.Missing = append(out.Missing, v)
			}
		}
		slices.Sort(out.Missing)
		for _, v := range ids {
			if !slices.Contains(ref.ExpectedIDs, v) {
				out.Added = append(out.Added, v)
			}
		}
	}
	networks := map[int64]*Network{}
	failed := failedStatus(a.Status)
	pending := len(ids) == 0 || !strings.EqualFold(a.Status, "running")
	uncertain := false
	for _, v := range ids {
		m := AppMember{ID: v, Tier: tiers[v]}
		vm, err := c.GetInstance(ctx, v)
		if IsNotFound(err) {
			pending = true
			out.Members = append(out.Members, m)
			continue
		}
		if err != nil {
			return nil, err
		}
		m.Status, m.NetworkID = vm.Status, vm.NetworkID
		out.Members = append(out.Members, m)
		failed = failed || failedStatus(vm.Status)
		pending = pending || !strings.EqualFold(vm.Status, "running")
		if vm.NetworkID <= 0 || ref.NetworkID != 0 && ref.NetworkID != vm.NetworkID {
			uncertain = true
			continue
		}
		net := networks[vm.NetworkID]
		if net == nil {
			net, err = c.GetNetwork(ctx, vm.NetworkID)
			if err != nil {
				return nil, err
			}
			networks[vm.NetworkID] = net
		}
		uncertain = uncertain || !matchesVMPlacement(vm, net)
	}
	switch {
	case failed:
		out.Delivery = "failed"
	case len(out.Added)+len(out.Missing) > 0:
		out.Delivery = "drifted"
	case uncertain:
		out.Delivery = "unverified"
	case pending:
		out.Delivery = "pending"
	default:
		out.Delivery = "running"
	}
	return out, nil
}

// CatalogAppExpectation ties delivery to the selected product and placement.
// Only creation waits. Refresh and import inspect one receipt snapshot.
type CatalogAppExpectation struct {
	AppReference
	ProductID  int64
	Code, Name string
	Nodes      int64
}

func (c *Client) WaitForCatalogApp(ctx context.Context, want CatalogAppExpectation) (*CatalogOrder, AppObservation, error) {
	check, err := c.waitCatalog(ctx, want.OrderID, nil)
	if err != nil && check.evidence.failure == nil {
		return check.item, AppObservation{Delivery: "unverified"}, err
	}
	app, err := c.catalogAppResult(ctx, want, check.item, check.evidence, true)
	return check.item, app, err
}

func (c *Client) VerifyCatalogApp(ctx context.Context, want CatalogAppExpectation, item *CatalogOrder) (AppObservation, error) {
	return c.catalogAppResult(ctx, want, item, c.inspectCatalog(ctx, item, true), false)
}

// Pin the workflow link before polling for visibility. Polling inventory
// again could combine a different execution with the original receipt.
func (c *Client) catalogAppResult(ctx context.Context, want CatalogAppExpectation, item *CatalogOrder, e catalogEvidence, wait bool) (AppObservation, error) {
	result := AppObservation{Delivery: "unverified"}
	if item == nil || item.ID != want.OrderID || item.Type.ID != want.ProductID || item.Type.Code != "" && item.Type.Code != want.Code {
		return result, fmt.Errorf("catalog application receipt does not match the ordered product")
	}
	if e.failure != nil {
		result.Delivery = "failed"
		return result, e.failure
	}
	id, execution, err := catalogAppLink(want.AppReference, item, e)
	if err != nil {
		return result, err
	}
	result.ID, result.ExecutionID = id, execution
	for {
		app, err := c.readApp(ctx, want.AppReference, id, execution)
		switch {
		case IsNotFound(err):
			result.Delivery = "pending"
		case err != nil:
			result.Delivery = "unverified"
			return result, fmt.Errorf("cannot verify application %d and its members (%s)", id, optionalReadIssue(err))
		case want.Name != "" && app.Name != want.Name:
			result.Delivery = "unverified"
			return result, fmt.Errorf("application name mismatch for ID %d", id)
		default:
			result = *app
			if want.Nodes > 0 && result.Delivery == "running" {
				count := int64(len(app.Members))
				if count < want.Nodes {
					result.Delivery = "pending"
				}
				if count > want.Nodes {
					result.Delivery = "drifted"
				}
			}
		}
		if result.Delivery == "running" {
			return result, nil
		}
		if !wait || result.Delivery != "pending" {
			return result, fmt.Errorf("application %d delivery %s, verify member placement, count and health", id, result.Delivery)
		}
		select {
		case <-ctx.Done():
			return result, fmt.Errorf("application %d delivery incomplete. Check inventory before retrying: %w", id, ctx.Err())
		case <-time.After(10 * time.Second):
		}
	}
}
