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
	type catalogItem struct {
		ID         int64
		Code, Name string
	}
	catalog, err := listInventory(c, ctx, "/catalog-item-types", "catalogItemTypes", func(i *catalogItem) int64 { return i.ID })
	if err != nil {
		return err
	}
	name := ""
	for _, item := range catalog {
		if item.Code == "pcx-peer" {
			name = item.Name
			break
		}
	}
	if name == "" {
		return fmt.Errorf("MTN Network Peering (pcx-peer) is unavailable in the catalog")
	}
	item := map[string]any{"type": map[string]string{"name": name}, "context": "appliance", "config": config}
	payload := map[string]any{"order": map[string]any{"items": []any{item}}}
	var response struct {
		Order struct{ Items []struct{ ID int64 } }
	}
	if err := c.post(ctx, "/catalog/orders", payload, &response); err != nil {
		return err
	}
	if len(response.Order.Items) != 1 || response.Order.Items[0].ID <= 0 {
		return fmt.Errorf("peering order returned no unique item ID, check Catalog > Inventory before retrying")
	}
	id := response.Order.Items[0].ID
	for {
		var result struct {
			Item struct {
				Status    string
				Execution struct{ Status string }
			}
		}
		err := c.get(ctx, fmt.Sprintf("/catalog/items/%d", id), nil, &result)
		if err != nil && !IsNotFound(err) {
			return fmt.Errorf("check peering order item %d: %w", id, err)
		}
		if strings.EqualFold(result.Item.Status, "failed") {
			return fmt.Errorf("peering order item %d failed, check Catalog > Inventory", id)
		}
		switch strings.ToLower(result.Item.Execution.Status) {
		case "success", "complete", "completed":
			return nil
		case "failed", "failure", "error", "cancelled", "canceled":
			return fmt.Errorf("peering order item %d ended with %q, check Catalog > Inventory", id, result.Item.Execution.Status)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("peering order item %d outcome unknown: %w", id, ctx.Err())
		case <-time.After(3 * time.Second):
		}
	}
}
