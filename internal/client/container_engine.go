package client

import (
	"context"
	"fmt"
	"net/netip"
)

const ContainerEngineCode = "mks"

type ContainerEngineInput struct {
	CatalogVMInput
	Layout, PodCIDR, ServiceCIDR, WorkerPlan string
	Workers, WorkerDisk                      int64
	WorkerGroups                             []string
	Autoscaler                               bool
	MinNodes, MaxNodes                       int64
}

func (c *Client) ContainerEngineOrder(ctx context.Context, in ContainerEngineInput) (CatalogOrderRequest, error) {
	var empty CatalogOrderRequest
	switch in.Layout {
	case "single", "ha3", "ha5":
	default:
		return empty, fmt.Errorf("cluster_layout must be single, ha3 or ha5")
	}
	if in.Workers < 1 || len(in.SecurityGroups) == 0 || len(in.DataVolumes) > 0 {
		return empty, fmt.Errorf("the managed cluster requires at least one worker, project security groups and root disks only")
	}
	if in.Autoscaler {
		if in.MinNodes < 1 || in.MaxNodes < in.MinNodes {
			return empty, fmt.Errorf("set positive autoscaler_min_nodes and autoscaler_max_nodes with minimum <= maximum")
		}
	} else if in.MinNodes != 0 || in.MaxNodes != 0 {
		return empty, fmt.Errorf("omit autoscaler bounds when enable_autoscaler is false")
	}
	pod, e1 := netip.ParsePrefix(in.PodCIDR)
	service, e2 := netip.ParsePrefix(in.ServiceCIDR)
	if e1 != nil || e2 != nil || !pod.Addr().Is4() || !service.Addr().Is4() || pod != pod.Masked() || service != service.Masked() || pod.Overlaps(service) {
		return empty, fmt.Errorf("pod_cidr and service_cidr must be non-overlapping IPv4 network prefixes with no host bits set")
	}
	version := catalogVersion{field: "k8s_version", engineKey: "cluster_layout", engine: in.Layout}
	return c.catalogVersionOrder(ctx, ContainerEngineCode, version, in.CatalogVMInput, func(order *CatalogOrderRequest, n *Network, choice catalogChoice) error {
		subnet, err := netip.ParsePrefix(n.CIDR)
		if err != nil || !subnet.Addr().Is4() || pod.Overlaps(subnet) || service.Overlaps(subnet) {
			return fmt.Errorf("cannot verify that the selected IPv4 network is separate from pod_cidr and service_cidr")
		}
		v := order.Values
		order.disallowDefaults = append(order.disallowDefaults, "defaultRepoAccount", "autoscalerMinNodes", "autoscalerMaxNodes")
		v["podCidr"], v["serviceCidr"] = in.PodCIDR, in.ServiceCIDR
		v["workerCount"], v["enableAutoscaler"] = in.Workers, in.Autoscaler
		if in.Autoscaler {
			v["autoscalerMinNodes"], v["autoscalerMaxNodes"] = in.MinNodes, in.MaxNodes
		}
		v["wsecuritygroups"] = v["securitygroups"]
		if len(in.WorkerGroups) > 0 {
			groups, err := c.catalogGroups(ctx, n.Zone.ID, fmt.Sprintf("pool-%d", n.ZonePool.ID), in.WorkerGroups)
			if err != nil {
				return err
			}
			v["wsecuritygroups"] = groups
		}
		return choice.workerSizing(v, in.CatalogVMInput, in.WorkerPlan, in.WorkerDisk)
	})
}
