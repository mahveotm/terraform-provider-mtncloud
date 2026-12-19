package client

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
)

type DatabaseNode struct {
	ID, Plan, RecoveryPoints int64
	Tier, Address            string
}

type DatabaseService struct {
	Status string
	AppID  int64
	Nodes  []DatabaseNode
}

// DatabaseService reads only control-plane evidence. No database credentials
// are sent to addresses obtained from tenant inventory.
func (c *Client) DatabaseService(ctx context.Context, w CatalogAppExpectation, snapshots bool) (DatabaseService, error) {
	var out DatabaseService
	item, err := c.GetCatalogOrder(ctx, w.OrderID)
	if err != nil {
		return out, err
	}
	product, err := c.CatalogOrderProduct(ctx, w.Code)
	if err != nil {
		return out, err
	}
	if item.Type.ID != product.ID || item.Type.Code != "" && item.Type.Code != w.Code || item.Execution == nil || item.Execution.ID == nil || *item.Execution.ID != w.ExecutionID {
		return out, fmt.Errorf("database product or execution differs from the supplied receipt")
	}
	if !catalogComplete(item.Execution.Status) && !catalogFailure(item.Status) && !catalogFailure(item.Execution.Status) {
		out.Status = "pending"
		return out, nil
	}
	w.ProductID = product.ID
	var members []AppMember
	if w.Code == ManagedDBCode {
		app, e := c.VerifyCatalogApp(ctx, w, item)
		out.Status = app.Delivery
		if e != nil && app.Delivery != "failed" && app.Delivery != "pending" && app.Delivery != "drifted" {
			return out, e
		}
		out.AppID = app.ID
		members = app.Members
	} else {
		v := c.VerifyCatalogVM(ctx, item, w.Name, w.NetworkID)
		out.Status = v.Status
		if v.Status == "running" && !v.Owned {
			return out, fmt.Errorf("database VM lacks a structured workflow link")
		}
		if v.Status == "running" && len(w.ExpectedIDs) > 0 && w.ExpectedIDs[0] != v.InstanceID {
			out.Status = "drifted"
		}
		members = []AppMember{{ID: v.InstanceID}}
	}
	if out.Status != "running" {
		return out, nil
	}
	network, err := c.GetNetwork(ctx, w.NetworkID)
	if err != nil {
		return out, err
	}
	prefix, err := netip.ParsePrefix(network.CIDR)
	if err != nil || network.ID != w.NetworkID {
		return out, fmt.Errorf("cannot verify database network CIDR")
	}
	seen := map[netip.Addr]bool{}
	for _, m := range members {
		vm, err := c.GetInstance(ctx, m.ID)
		if err != nil {
			return out, err
		}
		// Never trust a normalized address alone. It may come from an environment variable.
		cards := vm.server.Interfaces
		if len(cards) != 1 || cards[0].Network.ID != network.ID || vm.server.InternalIP != vm.IPAddress || len(vm.Containers) != 1 {
			return out, fmt.Errorf("database VM %d lacks consistent single-server network evidence", m.ID)
		}
		ip, err := netip.ParseAddr(vm.server.InternalIP)
		if w.Code != ManagedDBCode && !strings.EqualFold(vm.Name, w.Name) {
			return out, fmt.Errorf("standalone database name changed during lookup")
		}
		if err != nil || len(vm.AdditionalNetworkIDs) > 0 || !ip.IsPrivate() || !prefix.Contains(ip) || seen[ip] || vm.ID != m.ID || vm.NetworkID != network.ID || !matchesVMPlacement(vm, network) || !strings.EqualFold(vm.Status, "running") || vm.multipleServers || vm.incompleteInterfaces {
			return out, fmt.Errorf("cannot verify unique private database endpoint for VM %d", m.ID)
		}
		seen[ip] = true
		n := DatabaseNode{ID: m.ID, Plan: vm.Plan.ID, Tier: m.Tier, Address: ip.String()}
		if snapshots {
			rows, e := c.Snapshots(ctx, m.ID)
			if e != nil {
				return out, e
			}
			for _, r := range rows {
				switch strings.ToLower(r.Status) {
				case "complete", "available":
					n.RecoveryPoints++
				}
			}
		}
		out.Nodes = append(out.Nodes, n)
	}
	return out, nil
}
