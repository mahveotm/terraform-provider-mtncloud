package client

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
)

// Only project public lookup fields into state. In particular, never return
// task bodies, key material, user contacts or credential values.
type Reference struct {
	ID, Name, Status, CIDR, Address string
	NetworkID                       int64
}

var referenceRoutes = map[string][2]string{
	"ssl_certificates":     {"/certificates", "certificates"},
	"groups":               {"/groups", "groups"},
	"security_groups":      {"/security-groups", "securityGroups"},
	"network_subnets":      {"/subnets", "subnets"},
	"virtual_images":       {"/virtual-images", "virtualImages"},
	"datastores":           {"/data-stores", "datastores"},
	"storage_volumes":      {"/storage-volumes", "storageVolumes"},
	"storage_volume_types": {"/storage-volume-types", "storageVolumeTypes"},
	"key_pairs":            {"/key-pairs", "keyPairs"},
	"users":                {"/users", "users"},
	"tasks":                {"/tasks", "tasks"},
	"workflows":            {"/task-sets", "taskSets"},
}

func (c *Client) References(ctx context.Context, kind string, network, pool int64) ([]Reference, error) {
	var out []Reference
	switch kind {
	case "load_balancers":
		if network <= 0 {
			return nil, fmt.Errorf("network_id is required")
		}
		reply, err := c.runLB(ctx, "list", map[string]any{"networkId": strconv.FormatInt(network, 10)})
		if err != nil {
			return nil, err
		}
		list := reply.Result
		if !list.CanManage || list.LoadBalancers == nil || list.Total == nil || len(list.LoadBalancers) != *list.Total {
			return nil, fmt.Errorf("incomplete load balancer list")
		}
		seen := map[string]bool{}
		for _, row := range list.LoadBalancers {
			if row.ID == "" || seen[row.ID] {
				return nil, fmt.Errorf("invalid or duplicated load balancer ID")
			}
			seen[row.ID] = true
			lb, err := c.lbSnapshot(ctx, LBRef{NetworkID: network, LoadBalancerID: row.ID, Kind: "loadbalancer", ID: row.ID})
			if err != nil {
				return nil, err
			}
			if lb == nil {
				return nil, fmt.Errorf("load balancer list changed during lookup")
			}
			out = append(out, Reference{ID: lb.ID, Name: lb.Name, Status: lb.Status, Address: lb.VIPAddress, NetworkID: network})
		}
		return out, nil
	case "floating_ips":
		instances, err := c.ListInstances(ctx)
		if err != nil {
			return nil, err
		}
		for _, v := range instances {
			if v.ExternalIP != "" && v.ExternalIP != v.IPAddress {
				out = append(out, Reference{ID: strconv.FormatInt(v.ID, 10), Name: v.Name, Address: v.ExternalIP, NetworkID: v.NetworkID})
			}
		}
		return out, nil
	}
	route, ok := referenceRoutes[kind]
	if !ok {
		return nil, fmt.Errorf("unknown inventory %q", kind)
	}
	type row struct {
		ID                   int64
		Name, Username, CIDR string
		Status               json.RawMessage
		Network              ObjectRef
		Locations            []struct{ ZonePool ObjectRef }
	}
	rows, err := inventoryPages(c, ctx, route[0], route[1], func(r *row) int64 { return r.ID }, map[string]string{"direction": "asc"})
	if err != nil {
		return nil, err
	}
	for _, v := range rows {
		if kind == "users" {
			v.Name = v.Username
		}
		if network > 0 && v.Network.ID <= 0 {
			return nil, fmt.Errorf("subnet missing network scope")
		}
		if network > 0 && v.Network.ID != network {
			continue
		}
		if pool > 0 {
			match := false
			for _, loc := range v.Locations {
				if loc.ZonePool.ID == pool {
					match = true
				}
			}
			if !match {
				continue
			}
		}
		var status string
		if len(v.Status) > 0 && json.Unmarshal(v.Status, &status) != nil {
			var ref struct{ Name string }
			if json.Unmarshal(v.Status, &ref) != nil {
				return nil, fmt.Errorf("unrecognized inventory status")
			}
			status = ref.Name
		}
		out = append(out, Reference{ID: strconv.FormatInt(v.ID, 10), Name: v.Name, Status: status, CIDR: v.CIDR, NetworkID: v.Network.ID})
	}
	return out, nil
}
