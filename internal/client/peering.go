package client

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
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

func (c *Client) OrderPeering(ctx context.Context, config map[string]any) error {
	select {
	case peeringOrder <- struct{}{}:
		defer func() { <-peeringOrder }()
	case <-ctx.Done():
		return ctx.Err()
	}
	id, err := c.SubmitCatalogOrder(ctx, CatalogOrderRequest{Code: "pcx-peer", Values: config})
	if err != nil {
		return err
	}
	if _, err = c.WaitForCatalogExecution(ctx, id); err != nil || config["pcxAction"] != "delete" {
		return err
	}
	// A completed workflow can precede label removal. Keep dependent
	// routers in place and never resubmit the delete while confirming it.
	name, _ := config["pcxGroup"].(string)
	for {
		networks, err := c.peeringNetworks(ctx, name)
		if err != nil {
			return fmt.Errorf("cannot confirm removal of peering group %q after catalog item %d: %w", name, id, err)
		}
		if len(networks) == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("peering group %q still labels networks after catalog item %d: %w", name, id, ctx.Err())
		case <-time.After(3 * time.Second):
		}
	}
}
