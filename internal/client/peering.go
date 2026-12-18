package client

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

func PeeringLabels(labels []string) []string {
	var out []string
	for _, label := range labels {
		if strings.HasPrefix(label, "pcx-group:") {
			out = append(out, label)
		}
	}
	return out
}

// The peering network is hidden from tenants. The workflow marks each member
// network with the group name, and router interfaces identify its routers.
func (c *Client) peeringNetworks(ctx context.Context, name string) ([]int64, error) {
	var networks []int64
	nets, err := c.ListNetworks(ctx)
	if err != nil {
		return nil, err
	}
	for _, n := range nets {
		if slices.Contains(n.Labels, "pcx-group:"+name) {
			networks = append(networks, n.ID)
		}
	}
	return networks, nil
}

func (c *Client) GetPeering(ctx context.Context, name string) (routers, networks []int64, err error) {
	networks, err = c.peeringNetworks(ctx, name)
	if err != nil || len(networks) == 0 {
		return nil, nil, err
	}
	all, err := c.ListRouters(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range all {
		for _, id := range r.InternalNetworkIDs() {
			if slices.Contains(networks, id) {
				routers = append(routers, r.ID)
				break
			}
		}
	}
	return routers, networks, nil
}

// Orders can recalculate routes in other groups that share a router.
var peeringOrder = make(chan struct{}, 1)

// PendingPeering contains only the receipt and expected effect, never order
// parameters or execution output. A zero item ID means the reply was lost.
type PendingPeering struct {
	ItemID  int64
	Group   string
	Action  string
	Members []int64
}

func sameMembers(a, b []int64) bool {
	return len(a) == len(b) && !slices.ContainsFunc(a, func(id int64) bool { return !slices.Contains(b, id) })
}

func (c *Client) peeringReady(p PendingPeering) catalogReady {
	return func(ctx context.Context) (bool, error) {
		if p.Action == "delete" {
			nets, err := c.peeringNetworks(ctx, p.Group)
			return len(nets) == 0, err
		}
		routers, nets, err := c.GetPeering(ctx, p.Group)
		return len(nets) > 0 && sameMembers(routers, p.Members), err
	}
}

// CheckPeeringOrder makes one observation during refresh. It never submits.
// A terminal failure returns true with an error, an uncertain result false.
func (c *Client) CheckPeeringOrder(ctx context.Context, p PendingPeering) (bool, error) {
	if p.ItemID == 0 {
		return false, fmt.Errorf("MTN returned no inventory ID for %s of %q. Verify Catalog > Inventory and group membership before reconciling Terraform state manually", p.Action, p.Group)
	}
	check, err := c.checkCatalog(ctx, p.ItemID, c.peeringReady(p))
	if err == nil && !check.done {
		err = fmt.Errorf("catalog item %d for %s of %q is pending (%s). Refresh again before changing the group", p.ItemID, p.Action, p.Group, check.observation)
	}
	return check.done, err
}

func (c *Client) OrderPeering(ctx context.Context, config map[string]any, before, after []int64) (*PendingPeering, error) {
	select {
	case peeringOrder <- struct{}{}:
		defer func() { <-peeringOrder }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	action, _ := config["pcxAction"].(string)
	group, _ := config["pcxGroup"].(string)
	if action == "create" {
		group, _ = config["pcxNewGroup"].(string)
	}
	// Recheck under the order lock. A plan or earlier batch may be stale.
	have, nets, err := c.GetPeering(ctx, group)
	if err != nil {
		return nil, err
	}
	if action == "delete" && len(nets) == 0 {
		return nil, nil
	}
	if action == "create" && len(nets) > 0 {
		return nil, fmt.Errorf("peering group %q already exists. Verify ownership and import the group or choose another name", group)
	}
	if (action != "create" && len(nets) == 0) || !sameMembers(have, before) {
		return nil, fmt.Errorf("peering group %q changed before %s. Refresh the plan before continuing", group, action)
	}
	id, err := c.SubmitCatalogOrder(ctx, CatalogOrderRequest{Code: "pcx-peer", Values: config})
	p := &PendingPeering{ItemID: id, Group: group, Action: action, Members: after}
	if errors.Is(err, ErrCatalogOutcomeUnknown) {
		return p, err
	}
	if err != nil {
		return nil, err
	}
	check, err := c.waitCatalog(ctx, id, c.peeringReady(*p))
	if !check.done {
		return p, err
	}
	return nil, err
}
