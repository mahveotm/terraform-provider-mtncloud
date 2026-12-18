package client

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strings"
)

const KubernetesCode = "K8S"

type KubernetesInput struct {
	CatalogVMInput
	Masters, Workers, WorkerDisk int64
	WorkerPlan, VIP              string
}

func (c *Client) KubernetesOrder(ctx context.Context, in KubernetesInput) (CatalogOrderRequest, error) {
	var empty CatalogOrderRequest
	if in.Masters != 1 && in.Masters != 3 || in.Workers < 0 || len(in.SecurityGroups) == 0 {
		return empty, fmt.Errorf("select one or three control-plane nodes, a nonnegative worker count and security groups")
	}
	if in.Masters == 3 {
		n, e := c.GetNetwork(ctx, in.NetworkID)
		if e != nil {
			return empty, e
		}
		addr, e := netip.ParseAddr(in.VIP)
		prefix, pe := netip.ParsePrefix(n.CIDR)
		if e != nil || pe != nil || !addr.Is4() || !addr.IsGlobalUnicast() || !prefix.Contains(addr) || addr == prefix.Masked().Addr() || !prefix.Contains(addr.Next()) || addr.String() == n.Gateway || in.Workers == 0 {
			return empty, fmt.Errorf("HA requires workers and a reserved virtual IP in the source subnet")
		}
	} else if in.VIP != "" {
		return empty, fmt.Errorf("virtual IP requires three control-plane nodes")
	}
	if in.Workers == 0 && (in.WorkerPlan != "" || in.WorkerDisk != 0) {
		return empty, fmt.Errorf("omit worker settings for a single node")
	}
	clusters, e := c.KubernetesClusters(ctx)
	if e != nil {
		return empty, e
	}
	for _, v := range clusters {
		if strings.EqualFold(v.Name, in.Name) {
			return empty, fmt.Errorf("cluster name already visible, inspect inventory before ordering")
		}
	}
	return c.catalogVMOrderFor(ctx, KubernetesCode, "cni_provider", in.CatalogVMInput, &in)
}

type Cluster struct {
	ID                                 int64
	UUID, Name, Status, ServiceVersion string
	Type, Site, Zone                   ObjectRef
	Managed                            bool
	Servers                            []struct {
		ID                int64
		ComputeServerType struct{ NodeType string }
	}
	AutoScalerGroups []struct {
		ID                 int64
		Name               string
		MinNodes, MaxNodes int64
	}
}

func (k Cluster) kubernetes() bool {
	return k.Type.Code == "kubernetes-cluster" || k.Type.Code == "" && k.Type.Name == "Kubernetes Cluster"
}
func (c *Client) KubernetesClusters(ctx context.Context) ([]Cluster, error) {
	rows, e := listInventory[Cluster](c, ctx, "/clusters", "clusters", func(k *Cluster) int64 { return k.ID })
	if e != nil {
		return nil, e
	}
	return slices.DeleteFunc(rows, func(k Cluster) bool { return !k.kubernetes() }), nil
}
func (c *Client) Cluster(ctx context.Context, id int64) (*Cluster, error) {
	k, e := getByID[Cluster](c, ctx, fmt.Sprintf("/clusters/%d", id), "cluster")
	if e != nil {
		return nil, fmt.Errorf("cannot read cluster %d", id)
	}
	if id < 1 || k.ID != id || k.UUID == "" || !k.kubernetes() || k.Name == "" {
		return nil, fmt.Errorf("cannot verify Kubernetes cluster identity")
	}
	return k, nil
}
func (c *Client) KubernetesStatus(ctx context.Context, item *CatalogOrder, prior int64, name string, masters, workers int64) (int64, string, error) {
	evidence := c.inspectCatalog(ctx, item, true)
	if evidence.failure != nil {
		return prior, "failed", evidence.failure
	}
	if item.Execution == nil || !catalogComplete(item.Execution.Status) {
		return prior, "pending", nil
	}
	id := evidence.processCluster
	if id <= 0 || prior > 0 && prior != id {
		return prior, "unverified", fmt.Errorf("no consistent workflow cluster ID. Inspect MTN inventory before changing the order")
	}
	k, e := c.Cluster(ctx, id)
	if e != nil || name != "" && k.Name != name {
		return prior, "unverified", fmt.Errorf("cluster identity could not be verified")
	}
	if k.Status != "ok" || !k.matchesTopology(masters, workers) {
		return id, "unverified", fmt.Errorf("check cluster status and node count in MTN")
	}
	return id, "running", nil
}

func (k *Cluster) matchesTopology(masters, workers int64) bool {
	seen := map[int64]bool{}
	var control, data int64
	for _, node := range k.Servers {
		if node.ID <= 0 || seen[node.ID] {
			return false
		}
		seen[node.ID] = true
		switch node.ComputeServerType.NodeType {
		case "kube-master":
			control++
		case "kube-worker":
			data++
		default:
			return false
		}
	}
	return control > 0 && (masters == 0 || control == masters && data == workers)
}

type ClusterUpdate struct {
	ID            int64
	UpdateVersion string
}

func (c *Client) ClusterUpdates(ctx context.Context, id int64) ([]ClusterUpdate, error) {
	return listInventory[ClusterUpdate](c, ctx, fmt.Sprintf("/clusters/%d/available-updates", id), "updateDefinitions", func(u *ClusterUpdate) int64 { return u.ID })
}

func (c *Client) ClusterConfig(ctx context.Context, id int64, uuid string) (string, error) {
	if !c.verifiedHTTPS() {
		return "", fmt.Errorf("kubeconfig requires verified HTTPS")
	}
	k, e := c.Cluster(ctx, id)
	if e != nil || uuid == "" || k.UUID != uuid {
		return "", fmt.Errorf("verify cluster ID and UUID")
	}
	var reply struct{ ServiceAccess string }
	if e = c.get(ctx, fmt.Sprintf("/clusters/%d/api-config", id), nil, &reply); e != nil || strings.Trim(reply.ServiceAccess, "* \r\n\t") == "" {
		return "", fmt.Errorf("kubeconfig unavailable or redacted")
	}
	return reply.ServiceAccess, nil
}

type ClusterChange struct {
	ID, UpdateID, Min, Max       int64
	UUID, Current, Target, Group string
}

func (c *Client) ChangeCluster(ctx context.Context, in ClusterChange) error {
	k, e := c.Cluster(ctx, in.ID)
	if e != nil || in.UUID != k.UUID || k.Status != "ok" || !k.Managed || in.Current == "" || k.ServiceVersion != in.Current {
		return fmt.Errorf("verify the healthy managed cluster UUID and current version")
	}
	var payload map[string]any
	op := "execute-update"
	if in.UpdateID != 0 {
		rows, e := c.ClusterUpdates(ctx, in.ID)
		if e != nil || in.UpdateID < 1 || in.Target == "" || in.Current == in.Target || !slices.ContainsFunc(rows, func(x ClusterUpdate) bool { return x.ID == in.UpdateID && x.UpdateVersion == in.Target }) {
			return fmt.Errorf("version and update definition must match a currently offered update")
		}
		payload = map[string]any{"updateDefinitionId": in.UpdateID}
	} else {
		op = "configure-autoscaler"
		if in.Min < 1 || in.Max < in.Min || in.Group == "" || k.AutoScalerGroups == nil || len(k.AutoScalerGroups) > 1 {
			return fmt.Errorf("verify autoscaler inventory and positive worker bounds")
		}
		group := map[string]any{"name": in.Group, "minNodes": in.Min, "maxNodes": in.Max}
		if len(k.AutoScalerGroups) == 1 {
			existing := k.AutoScalerGroups[0]
			if existing.Name != in.Group || existing.ID <= 0 {
				return fmt.Errorf("autoscaler group identity mismatch")
			}
			group["id"] = existing.ID
		}
		payload = map[string]any{"cluster": map[string]any{"autoScalerEnabled": true, "autoScalerGroups": []any{group}}}
	}
	var reply struct{ Success bool }
	if e = c.post(ctx, fmt.Sprintf("/clusters/%d/%s", k.ID, op), payload, &reply); e != nil || !reply.Success {
		return fmt.Errorf("operation unconfirmed, inspect cluster activity before retrying")
	}
	return nil
}
