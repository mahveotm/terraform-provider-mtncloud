package client

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
)

// Inventory endpoints may cap max below the requested page size. Advance by
// the actual number returned, and reject incomplete or repeated pages.
func listInventory[T any](c *Client, ctx context.Context, path, listKey string, idOf func(*T) int64) ([]T, error) {
	return readInventory(c, ctx, path, listKey, idOf, nil, false)
}

// Named lookups and placement reviews both need a complete, stable count.
func inventoryPages[T any](c *Client, ctx context.Context, path, listKey string, idOf func(*T) int64, filters map[string]string) ([]T, error) {
	return readInventory(c, ctx, path, listKey, idOf, filters, true)
}

func readInventory[T any](c *Client, ctx context.Context, path, listKey string, idOf func(*T) int64, filters map[string]string, requireTotal bool) ([]T, error) {
	var rows []T
	total := -1
	seen := make(map[int64]bool)
	for {
		query := map[string]string{"max": "500", "offset": strconv.Itoa(len(rows)), "sort": "id", "direction": "asc"}
		for k, v := range filters {
			query[k] = v
		}
		var env map[string]json.RawMessage
		if err := c.get(ctx, path, query, &env); err != nil {
			return nil, err
		}
		var page []T
		if err := json.Unmarshal(env[listKey], &page); err != nil || page == nil {
			return nil, fmt.Errorf("invalid %s collection from %s", listKey, path)
		}
		var meta struct {
			Total  *int
			Offset *int
		}
		if raw := env["meta"]; raw != nil {
			if err := json.Unmarshal(raw, &meta); err != nil {
				return nil, err
			}
		}
		if requireTotal {
			if meta.Total == nil || *meta.Total < len(rows)+len(page) || total >= 0 && *meta.Total != total {
				return nil, fmt.Errorf("cannot confirm complete %s inventory", listKey)
			}
			total = *meta.Total
		}
		if (meta.Offset != nil && *meta.Offset != len(rows)) || (len(page) == 0 && meta.Total != nil && *meta.Total > len(rows)) {
			return nil, fmt.Errorf("unexpected %s page at offset %d", listKey, len(rows))
		}

		for i := range page {
			id := idOf(&page[i])
			if id <= 0 || seen[id] {
				return nil, fmt.Errorf("invalid or repeated %s ID %d at offset %d", listKey, id, len(rows)+i)
			}
			seen[id] = true
		}
		rows = append(rows, page...)
		if meta.Total == nil || len(rows) >= *meta.Total {
			return rows, nil
		}
	}
}

func (c *Client) ListRouters(ctx context.Context) ([]Router, error) {
	return listInventory[Router](c, ctx, "/networks/routers", "networkRouters", func(v *Router) int64 { return v.ID })
}

func (c *Client) ListNetworks(ctx context.Context) ([]Network, error) {
	return listInventory[Network](c, ctx, "/networks", "networks", func(v *Network) int64 { return v.ID })
}

func (c *Client) ListInstances(ctx context.Context) ([]Instance, error) {
	rows, err := listInventory[InstanceDetail](c, ctx, "/instances", "instances", func(v *InstanceDetail) int64 { return v.ID })
	if err != nil {
		return nil, err
	}
	instances := make([]Instance, len(rows))
	for i := range rows {
		instances[i] = *rows[i].Normalize()
	}
	return instances, nil
}
