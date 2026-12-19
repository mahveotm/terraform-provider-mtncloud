package client

import (
	"context"
	"fmt"
	"maps"
	"strconv"
	"time"
)

// KubernetesBinding is evidence about an order, never authority to delete
// servers. Node roles are frozen on the first complete placement check.
type KubernetesBinding struct {
	ExecutionID, ClusterID int64
	UUID                   string
	Roles                  map[string]string
}

type KubernetesExpectation struct {
	KubernetesBinding
	CatalogScope
	ProductID, NetworkID, Masters, Workers int64
	Name                                   string
}

type KubernetesDelivery struct {
	KubernetesBinding
	Status string
}

func (c *Client) WaitForKubernetes(ctx context.Context, id int64, w KubernetesExpectation) (*CatalogOrder, KubernetesDelivery, error) {
	var last *CatalogOrder
	for {
		check, err := c.checkCatalog(ctx, id, nil)
		if check.item != nil {
			last = check.item
			result, issue := c.kubernetesDelivery(ctx, w, last, check.evidence)
			if issue != nil || check.done {
				return last, result, issue
			}
			w.KubernetesBinding = result.KubernetesBinding
		}
		if err != nil {
			return last, KubernetesDelivery{w.KubernetesBinding, "unverified"}, err
		}
		select {
		case <-ctx.Done():
			return last, KubernetesDelivery{w.KubernetesBinding, "unverified"}, fmt.Errorf("catalog item %d outcome unknown. Inspect inventory before retrying: %w", id, ctx.Err())
		case <-time.After(3 * time.Second):
		}
	}
}

func (c *Client) VerifyKubernetes(ctx context.Context, w KubernetesExpectation, item *CatalogOrder) (KubernetesDelivery, error) {
	return c.kubernetesDelivery(ctx, w, item, c.inspectCatalog(ctx, item, true))
}

func (c *Client) kubernetesDelivery(ctx context.Context, w KubernetesExpectation, item *CatalogOrder, e catalogEvidence) (KubernetesDelivery, error) {
	out := KubernetesDelivery{w.KubernetesBinding, "unverified"}
	issue := func(status, reason string) (KubernetesDelivery, error) {
		out.Status = status
		return out, fmt.Errorf("catalog item %d: %s. Inspect the original workflow and cluster before retrying", item.ID, reason)
	}
	if w.ProductID <= 0 || item.Type.ID != w.ProductID || item.Type.Code != "" && item.Type.Code != KubernetesCode {
		return issue("unverified", "unexpected product")
	}
	var execution int64
	if item.Execution != nil && item.Execution.ID != nil {
		execution = *item.Execution.ID
	}
	if w.ExecutionID > 0 && w.ExecutionID != execution {
		return issue("unverified", "workflow link changed or missing")
	}
	if execution > 0 {
		out.ExecutionID = execution
	}
	if e.failure != nil {
		out.Status = "failed"
		return out, e.failure
	}
	if item.Execution == nil || !catalogComplete(item.Execution.Status) {
		out.Status = "pending"
		return out, nil
	}
	if execution < 1 || e.processCluster < 1 || w.ClusterID > 0 && w.ClusterID != e.processCluster {
		return issue("unverified", "missing or inconsistent workflow cluster link")
	}
	k, err := c.Cluster(ctx, e.processCluster)
	if err != nil || w.Name != "" && k.Name != w.Name || w.UUID != "" && w.UUID != k.UUID {
		return issue("unverified", "cluster identity could not be confirmed")
	}
	out.ClusterID, out.UUID = k.ID, k.UUID
	if failedStatus(k.Status) {
		return issue("failed", "cluster reports failure")
	}
	if k.Status != "ok" || w.Name == "" || w.NetworkID <= 0 || w.Masters <= 0 {
		return issue("unverified", "healthy cluster and adopted order inputs required")
	}
	roles, masters, workers, ok := k.topology()
	if !ok {
		return issue("unverified", "missing, duplicate or unknown node identity")
	}
	if masters != w.Masters || w.Roles == nil && workers != w.Workers {
		return issue("drifted", "node counts differ from the order")
	}
	scaled := false
	if w.Roles != nil && !maps.Equal(w.Roles, roles) {
		if !k.workerScaling(w.Roles, roles, workers) {
			return issue("drifted", "node membership or roles changed")
		}
		scaled = true
	}
	if err := c.verifyKubePlacement(ctx, w, k); err != nil {
		return issue("unverified", err.Error())
	}
	if scaled {
		return issue("scaled", "worker membership changed within reported autoscaler bounds. Verify scaling activity in MTN")
	}
	out.Roles = roles
	out.Status = "running"
	return out, nil
}

func (k *Cluster) topology() (roles map[string]string, masters, workers int64, ok bool) {
	roles = make(map[string]string, len(k.Servers))
	for _, node := range k.Servers {
		key := strconv.FormatInt(node.ID, 10)
		if node.ID <= 0 || roles[key] != "" {
			return
		}
		role := node.ComputeServerType.NodeType
		switch role {
		case "kube-master":
			masters++
		case "kube-worker":
			workers++
		default:
			return
		}
		roles[key] = role
	}
	ok = masters > 0
	return
}

// A pure worker expansion or contraction is consistent with scaling. A
// replacement, role change or moved control plane always warrants review.
func (k *Cluster) workerScaling(before, after map[string]string, workers int64) bool {
	if !formFlag(k.AutoScalerEnabled) || len(k.AutoScalerGroups) != 1 || len(before) == len(after) {
		return false
	}
	g := k.AutoScalerGroups[0]
	if g.ID <= 0 || g.Name == "" || g.MinNodes < 1 || workers < g.MinNodes || workers > g.MaxNodes {
		return false
	}
	smaller, larger := before, after
	if len(before) > len(after) {
		smaller, larger = after, before
	}
	for id, role := range smaller {
		if larger[id] != role {
			return false
		}
	}
	for id, role := range larger {
		if smaller[id] == "" && role != "kube-worker" {
			return false
		}
	}
	return true
}

func (c *Client) verifyKubePlacement(ctx context.Context, w KubernetesExpectation, k *Cluster) error {
	group, cloud, pool, err := c.catalogPlacement(ctx, w.CatalogScope)
	if err != nil || pool == nil || pool.ID <= 0 || projectNumber(pool.ProvisioningCode()) != pool.ID || k.Site.ID != group || k.Zone.ID != cloud {
		return fmt.Errorf("cannot confirm cluster group and cloud")
	}
	net, err := c.GetNetwork(ctx, w.NetworkID)
	if err != nil || (net.Active != nil && !bool(*net.Active)) || failedStatus(net.Status) || RemovalPending(net.Status) || net.Group.ID != group || net.Zone.ID != cloud || net.ZonePool.ID != pool.ID {
		return fmt.Errorf("cannot confirm network placement")
	}
	for _, node := range k.Servers {
		var result struct {
			Server struct {
				ID, ZoneID, SiteID int64
				ResourcePoolID     any
				Interfaces         []instanceInterface
			}
		}
		err := c.get(ctx, fmt.Sprintf("/servers/%d", node.ID), nil, &result)
		s := result.Server
		if err != nil || s.ID != node.ID || s.ZoneID != cloud || s.SiteID != group || projectNumber(s.ResourcePoolID) != pool.ID || len(s.Interfaces) != 1 || s.Interfaces[0].Network.ID != w.NetworkID {
			return fmt.Errorf("cannot confirm server %d project and single-network placement", node.ID)
		}
	}
	return nil
}
