package client

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"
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
	return c.catalogVersionOrder(ctx, KubernetesCode, catalogVersion{field: "cni_provider"}, in.CatalogVMInput, in.configure)
}

func (c *Client) checkClusterName(ctx context.Context, name string) error {
	clusters, e := c.KubernetesClusters(ctx)
	if e != nil {
		return e
	}
	for _, v := range clusters {
		if strings.EqualFold(v.Name, name) {
			return fmt.Errorf("cluster name already visible, inspect inventory before ordering")
		}
	}
	return nil
}

func (k KubernetesInput) configure(order *CatalogOrderRequest, _ *Network, choice catalogChoice) error {
	order.disallowDefaults = []string{"master_floatingip", "worker_floatingip"}
	values := order.Values
	for old, next := range map[string]string{"plan": "master_plan", "networks": "master_network", "volumes": "master_volumes", "securitygroups": "master_securitygroups"} {
		values[next] = values[old]
		delete(values, old)
	}
	values["single_node_cluster"] = k.Workers == 0
	values["k8s_master_count"] = k.Masters
	values["k8s_worker_count"] = k.Workers
	if k.VIP != "" {
		values["k8s_api_endpoint"] = k.VIP
	}
	if k.Workers > 0 {
		values["worker_securitygroups"] = values["master_securitygroups"]
		values["worker_network"] = values["master_network"]
		return choice.workerSizing(values, k.CatalogVMInput, k.WorkerPlan, k.WorkerDisk)
	}
	return nil
}

func (choice catalogChoice) workerSizing(values map[string]any, in CatalogVMInput, plan string, size int64) error {
	if plan == "" {
		plan = in.Plan
	}
	selected, err := choice("worker_plan", plan)
	if err != nil {
		return err
	}
	id, err := strconv.ParseInt(selected, 10, 64)
	if err != nil || id < 1 {
		return fmt.Errorf("invalid worker plan")
	}
	if size == 0 {
		size = in.RootVolumeSize
	}
	if size < 1 {
		return fmt.Errorf("worker disk size must be positive")
	}
	values["worker_plan"] = id
	values["worker_volumes"] = []catalogDisk{{Name: "root", Root: true, Size: size}}
	return nil
}

type Cluster struct {
	ID                                 int64
	UUID, Name, Status, ServiceVersion string
	Type, Site, Zone                   ObjectRef
	Managed                            Flag
	AutoScalerEnabled                  *Flag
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
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	// An overlapping operation must not issue a second write on stale inventory.
	if _, busy := c.clusterChanges.LoadOrStore(in.ID, struct{}{}); busy {
		return fmt.Errorf("another maintenance request for cluster %d is in progress", in.ID)
	}
	defer c.clusterChanges.Delete(in.ID)
	k, e := c.Cluster(ctx, in.ID)
	if e != nil || in.UUID != k.UUID || k.Status != "ok" || !bool(k.Managed) || in.Current == "" {
		return fmt.Errorf("verify the healthy managed cluster UUID and current version")
	}
	var payload map[string]any
	op := "execute-update"
	var groupID int64
	if in.UpdateID > 0 && in.Target != "" && in.Current != in.Target && k.ServiceVersion == in.Target {
		return nil
	}
	if k.ServiceVersion != in.Current {
		return fmt.Errorf("current cluster version changed, refresh before maintenance")
	}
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
			groupID = existing.ID
			if k.scalerMatches(in, groupID) {
				return nil
			}
			group["id"] = existing.ID
		}
		payload = map[string]any{"cluster": map[string]any{"autoScalerEnabled": true, "autoScalerGroups": []any{group}}}
	}
	// Never replay maintenance writes after throttling or renewal. The normal
	// client still handles authentication and read retries while polling.
	once := *c
	once.singleAttempt = true
	var reply struct{ Success Flag }
	if e = once.post(ctx, fmt.Sprintf("/clusters/%d/%s", k.ID, op), payload, &reply); e != nil || !bool(reply.Success) {
		return fmt.Errorf("cluster %d maintenance unconfirmed. Inspect cluster activity and refresh before retrying", in.ID)
	}
	return c.waitClusterChange(ctx, in, groupID)
}

func (k *Cluster) scalerMatches(in ClusterChange, id int64) bool {
	if !formFlag(k.AutoScalerEnabled) || len(k.AutoScalerGroups) != 1 {
		return false
	}
	g := k.AutoScalerGroups[0]
	return g.ID > 0 && (id == 0 || g.ID == id) && g.Name == in.Group && g.MinNodes == in.Min && g.MaxNodes == in.Max
}

func (c *Client) waitClusterChange(ctx context.Context, in ClusterChange, groupID int64) error {
	for {
		k, err := c.Cluster(ctx, in.ID)
		if err != nil || k.UUID != in.UUID || !bool(k.Managed) || failedStatus(k.Status) || RemovalPending(k.Status) {
			return fmt.Errorf("cannot verify cluster %d after maintenance submission. Inspect cluster activity before retrying", in.ID)
		}
		if k.Status == "ok" {
			if in.UpdateID > 0 && k.ServiceVersion == in.Target {
				return nil
			}
			if k.ServiceVersion != in.Current {
				return fmt.Errorf("unexpected version on cluster %d after submission. Check MTN before retrying", in.ID)
			}
			if in.UpdateID == 0 {
				if k.scalerMatches(in, groupID) {
					return nil
				}
				if len(k.AutoScalerGroups) > 1 || len(k.AutoScalerGroups) == 1 && (k.AutoScalerGroups[0].Name != in.Group || groupID > 0 && k.AutoScalerGroups[0].ID != groupID) {
					return fmt.Errorf("autoscaler identity changed on cluster %d. Check MTN before retrying", in.ID)
				}
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("cluster %d maintenance was submitted but completion is unknown. Inspect activity before retrying: %w", in.ID, ctx.Err())
		case <-time.After(10 * time.Second):
		}
	}
}
