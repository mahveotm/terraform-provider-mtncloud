package client

import (
	"context"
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
func (c *Client) GetPeering(ctx context.Context, name string) (routers, networks []int64, err error) {
	nets, err := c.ListNetworks(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, n := range nets {
		if slices.Contains(n.Labels, "pcx-group:"+name) {
			networks = append(networks, n.ID)
		}
	}
	if len(networks) == 0 {
		return nil, nil, nil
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
	_, err = c.WaitForCatalogExecution(ctx, id)
	return err
}
