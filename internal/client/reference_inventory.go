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
	RootVolume, Resizeable, IsEncrypted *bool
	MaxStorage                          int64
	VolumeType                          string
	ID, Name, Status, CIDR, Address     string
	NetworkID                           int64
	ExternalID                          string
	Active, DHCPServer                  *Flag
	CloudIDs                            []int64
}

var referenceRoutes = map[string][2]string{
	"storage_servers":      {"/storage-servers", "storageServers"},
	"backup_jobs":          {"/backups/jobs", "jobs"},
	"backups":              {"/backups", "backups"},
	"backup_types":         {"/backups/types", "backupTypes"},
	"backup_results":       {"/backups/results", "results"},
	"backup_restores":      {"/backups/restores", "restores"},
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

type ReferenceScope struct {
	NetworkID, PoolID, CloudID, InstanceID int64
}

func (c *Client) References(ctx context.Context, kind string, scope ReferenceScope) ([]Reference, error) {
	network, pool := scope.NetworkID, scope.PoolID
	var out []Reference
	switch kind {
	case "kubernetes_clusters":
		rows, e := c.KubernetesClusters(ctx)
		if e != nil {
			return nil, e
		}
		for _, x := range rows {
			out = append(out, Reference{ID: strconv.FormatInt(x.ID, 10), Name: x.Name, Status: x.Status})
		}
		return out, nil
	case "instance_snapshots":
		if scope.InstanceID < 1 {
			return nil, fmt.Errorf("instance_id is required")
		}
		rows, e := c.Snapshots(ctx, scope.InstanceID)
		if e != nil {
			return nil, e
		}
		for _, x := range rows {
			out = append(out, Reference{ID: strconv.FormatInt(x.ID, 10), Name: x.Name, Status: x.Status})
		}
		return out, nil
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
		RootVolume, Resizeable, IsEncrypted *bool
		MaxStorage                          int64
		Type                                ObjectRef       `json:"-"`
		VolumeKind                          json.RawMessage `json:"type"`
		ID                                  int64
		Name, Username, CIDR                string
		Backup                              ObjectRef
		LastStatus                          string
		Status                              json.RawMessage
		Network                             ObjectRef
		Locations                           []struct {
			ZonePool, Zone     ObjectRef
			Status, ExternalID string
		}
		Active, DHCPServer *Flag
		Zones              []ZoneRef
		CloudIDs           []int64
	}
	rows, err := inventoryPages(c, ctx, route[0], route[1], func(r *row) int64 { return r.ID }, map[string]string{"direction": "asc"})
	if err != nil {
		return nil, err
	}
	var scopedNetworks map[int64]bool
	if kind == "network_subnets" && pool > 0 {
		networks, err := inventoryPages(c, ctx, "/networks", "networks", func(n *Network) int64 { return n.ID }, map[string]string{"direction": "asc"})
		if err != nil {
			return nil, err
		}
		scopedNetworks = map[int64]bool{}
		for _, n := range networks {
			if network > 0 && n.ID != network {
				continue
			}
			if n.ZonePool.ID == 0 || (scope.CloudID > 0 && n.Zone.ID == 0) {
				detail, err := c.GetNetwork(ctx, n.ID)
				if err != nil {
					return nil, err
				}
				n = *detail
			}
			if n.ZonePool.ID == pool && (scope.CloudID == 0 || n.Zone.ID == scope.CloudID) {
				scopedNetworks[n.ID] = true
			}
		}
	}
	for _, v := range rows {
		if kind == "users" {
			v.Name = v.Username
		}
		if (network > 0 || scopedNetworks != nil) && v.Network.ID <= 0 {
			return nil, fmt.Errorf("subnet missing network scope")
		}
		if network > 0 && v.Network.ID != network {
			continue
		}
		if scopedNetworks != nil && !scopedNetworks[v.Network.ID] {
			continue
		}
		var status string
		if len(v.Status) > 0 && json.Unmarshal(v.Status, &status) != nil {
			var ref struct{ Name string }
			if json.Unmarshal(v.Status, &ref) != nil {
				return nil, fmt.Errorf("unrecognized inventory status")
			}
			status = ref.Name
		}
		if kind == "backup_results" || kind == "backup_restores" {
			v.Name = v.Backup.Name
		}
		if kind == "backups" {
			status = v.LastStatus
		}
		ref := Reference{ID: strconv.FormatInt(v.ID, 10), Name: v.Name, Status: status, CIDR: v.CIDR, NetworkID: v.Network.ID, Active: v.Active, DHCPServer: v.DHCPServer}
		switch kind {
		case "storage_volumes":
			if len(v.VolumeKind) > 0 {
				if e := json.Unmarshal(v.VolumeKind, &v.Type); e != nil {
					return nil, e
				}
			}
			ref.VolumeType = v.Type.Code
			ref.MaxStorage, ref.RootVolume, ref.Resizeable, ref.IsEncrypted = v.MaxStorage, v.RootVolume, v.Resizeable, v.IsEncrypted
		case "groups":
			g := Group{CloudIDs: v.CloudIDs, Zones: v.Zones}
			g.normalize()
			ref.CloudIDs = g.CloudIDs
		case "security_groups":
			// The cloud UUID belongs to a placement. Never pick one arbitrarily.
			matches := 0
			for _, l := range v.Locations {
				if pool > 0 && l.ZonePool.ID != pool || scope.CloudID > 0 && l.Zone.ID != scope.CloudID {
					continue
				}
				matches++
				ref.ExternalID, ref.Status = l.ExternalID, l.Status
			}
			if pool > 0 && matches == 0 {
				continue
			}
			if matches != 1 {
				ref.ExternalID, ref.Status = "", ""
			}
		}
		out = append(out, ref)
	}
	return out, nil
}
