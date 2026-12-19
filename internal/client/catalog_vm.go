package client

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// CatalogVMInput covers the placement and sizing widgets shared by
// catalog workflows. Catalog and compute plan IDs can differ.
type CatalogVMInput struct {
	Group, ResourcePool, Name, Plan, Version string
	CloudID, NetworkID, RootVolumeSize       int64
	DataVolumes                              []int64
	SecurityGroups                           []string
}

type catalogDisk struct {
	Name string `json:"name"`
	Root bool   `json:"rootVolume"`
	Size int64  `json:"size"`
}

type catalogNIC struct {
	Primary bool              `json:"primaryInterface"`
	Network map[string]string `json:"network"`
}

func (c *Client) catalogVMOrder(ctx context.Context, code, versionKey string, in CatalogVMInput) (CatalogOrderRequest, error) {
	return c.catalogVMOrderFor(ctx, code, versionKey, in, nil)
}
func (c *Client) catalogVMOrderFor(ctx context.Context, code, versionKey string, in CatalogVMInput, k *KubernetesInput) (CatalogOrderRequest, error) {
	return c.catalogVersionOrder(ctx, code, catalogVersion{field: versionKey}, in, k)
}

// Some forms condition the version on a separate engine selector.
// Only a product adapter can supply these non-secret option dependencies.
type catalogVersion struct{ field, engineKey, engine string }

func (c *Client) catalogVersionOrder(ctx context.Context, code string, version catalogVersion, in CatalogVMInput, k *KubernetesInput) (CatalogOrderRequest, error) {
	var empty CatalogOrderRequest
	if in.NetworkID <= 0 || in.RootVolumeSize <= 0 || in.CloudID < 0 {
		return empty, fmt.Errorf("the catalog order requires a positive network ID and root disk size in GiB, and a positive cloud ID if specified")
	}
	for _, v := range []string{in.ResourcePool, in.Name, in.Plan, in.Version} {
		if strings.TrimSpace(v) == "" {
			return empty, fmt.Errorf("the catalog order requires a project, name, plan, and version")
		}
	}
	group, cloud, pool, err := c.catalogPlacement(ctx, CatalogScope{Group: in.Group, CloudID: in.CloudID, ResourcePool: in.ResourcePool})
	if err != nil {
		return empty, err
	}
	if pool == nil || pool.ID <= 0 || pool.ProvisioningCode() != fmt.Sprintf("pool-%d", pool.ID) {
		return empty, fmt.Errorf("cannot verify catalog project ID and provisioning code")
	}
	net, err := c.GetNetwork(ctx, in.NetworkID)
	if err != nil {
		return empty, err
	}
	if net.Zone.ID != cloud || net.Group.ID != group || net.ZonePool.ID != pool.ID {
		return empty, fmt.Errorf("network %d must belong to the selected group, cloud and project", in.NetworkID)
	}
	if (net.Active != nil && !bool(*net.Active)) || failedStatus(net.Status) || RemovalPending(net.Status) {
		return empty, fmt.Errorf("network %d is not active", in.NetworkID)
	}

	if err := c.checkOrderName(ctx, in.Name, pool.ID); err != nil {
		return empty, err
	}
	item, err := c.CatalogItemBy(ctx, 0, code, "")
	if err != nil {
		return empty, err
	}
	fields, err := c.CatalogFields(ctx, item.ID)
	if err != nil {
		return empty, err
	}
	groupID, cloudID, poolCode := strconv.FormatInt(group, 10), strconv.FormatInt(cloud, 10), pool.ProvisioningCode()
	choice := func(key, selector string) (string, error) {
		var f CatalogField
		for _, field := range fields {
			if field.FieldName == key {
				if f.FieldName != "" {
					return "", fmt.Errorf("duplicate catalog field %q", key)
				}
				f = field
			}
		}
		if f.ID <= 0 || f.Type != "select" {
			return "", fmt.Errorf("missing catalog selector %q", key)
		}
		query := map[string]string{
			"group-vpn": groupID, "cloud": cloudID, "resourcepool": poolCode, "config.customOptions.resourcepool": poolCode,
		}
		if key == version.field && version.engineKey != "" {
			query[version.engineKey] = version.engine
			query["config.customOptions."+version.engineKey] = version.engine
		}
		opts, err := c.readCatalogOptions(ctx, item.ID, f, query)
		if err != nil {
			return "", err
		}
		var value string
		for _, opt := range opts {
			if opt.Name == selector || opt.Value == selector {
				if value != "" && value != opt.Value {
					return "", fmt.Errorf("ambiguous catalog %s, use a unique option value", key)
				}
				if k != nil && key == "master_plan" && strings.HasPrefix(opt.Name, "G1S") {
					return "", fmt.Errorf("control plane requires at least G2S2")
				}
				value = opt.Value
			}
		}
		if value == "" {
			return "", fmt.Errorf("the selected %s is unavailable in this project. Check mtncloud_catalog_options", key)
		}
		return value, nil
	}
	planKey := "plan"
	if k != nil {
		planKey = "master_plan"
	}
	plan, err := choice(planKey, in.Plan)
	if err != nil {
		return empty, err
	}
	planID, err := strconv.ParseInt(plan, 10, 64)
	if err != nil || planID <= 0 {
		return empty, fmt.Errorf("the catalog plan has no valid numeric catalog ID")
	}
	resolved, err := choice(version.field, in.Version)
	if err != nil {
		return empty, err
	}
	volumes := []catalogDisk{{Name: "root", Root: true, Size: in.RootVolumeSize}}
	for i, size := range in.DataVolumes {
		if size <= 0 {
			return empty, fmt.Errorf("data volume size must be positive")
		}
		volumes = append(volumes, catalogDisk{Name: fmt.Sprintf("data-%d", i+1), Size: size})
	}
	values := map[string]any{
		"group-vpn": groupID, "cloud": cloudID, "resourcepool": poolCode,
		"name": in.Name, "plan": planID, version.field: resolved,
		"volumes":  volumes,
		"networks": []catalogNIC{{Primary: true, Network: map[string]string{"id": fmt.Sprintf("network-%d", net.ID)}}},
	}
	if version.engineKey != "" {
		values[version.engineKey] = version.engine
	}
	if len(in.SecurityGroups) > 0 {
		ids, err := c.ResolveInstanceGroups(ctx, cloud, poolCode, in.SecurityGroups)
		if err != nil {
			return empty, err
		}
		slices.Sort(ids)
		values["securitygroups"] = idObjects(slices.Compact(ids))
	}
	if k != nil {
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
			wp := k.WorkerPlan
			if wp == "" {
				wp = in.Plan
			}
			selected, e := choice("worker_plan", wp)
			if e != nil {
				return empty, e
			}
			wid, e := strconv.ParseInt(selected, 10, 64)
			if e != nil || wid < 1 {
				return empty, fmt.Errorf("invalid worker plan")
			}
			size := k.WorkerDisk
			if size == 0 {
				size = in.RootVolumeSize
			}
			values["worker_plan"] = wid
			values["worker_volumes"] = []catalogDisk{{Name: "root", Root: true, Size: size}}
			values["worker_securitygroups"] = values["master_securitygroups"]
			values["worker_network"] = values["master_network"]
		}
		return CatalogOrderRequest{Code: code, ProductID: item.ID, Values: values, disallowDefaults: []string{"master_floatingip", "worker_floatingip"}}, nil
	}
	return CatalogOrderRequest{Code: code, ProductID: item.ID, version: version, Values: values, disallowDefaults: []string{"floatingip"}}, nil
}

// A same-name VM is grounds to stop and investigate, never proof of ownership.
func (c *Client) checkOrderName(ctx context.Context, name string, project int64) error {
	instances, err := c.ListInstances(ctx)
	if err != nil {
		return fmt.Errorf("cannot check existing instance names (%s)", optionalReadIssue(err))
	}
	for _, vm := range instances {
		if !strings.EqualFold(vm.Name, name) {
			continue
		}
		pool := vm.Config.ResourcePoolID
		if pool == nil || fmt.Sprint(pool) == "" || NormalizeResourcePoolID(fmt.Sprint(pool)) == fmt.Sprintf("pool-%d", project) {
			return fmt.Errorf("an instance with this name is visible in the project or has unknown placement. Check Catalog > Inventory before submitting another order")
		}
	}
	return nil
}

func (c *Client) checkAppName(ctx context.Context, name string) error {
	apps, err := c.ListApps(ctx)
	if err != nil {
		return fmt.Errorf("cannot check application name availability")
	}
	for _, app := range apps {
		if strings.EqualFold(app.Name, name) {
			return fmt.Errorf("application name already in use")
		}
	}
	return nil
}

// Recheck selectors at submission. MTN can declare the engine only in a
// visibility condition, even when version choices need it in their query.
func (v catalogVersion) checkSelectors(fields map[string]orderField) error {
	if v.field == "" {
		return nil
	}
	version := fields[v.field]
	if version.Type != "select" {
		return fmt.Errorf("expected a version selector for %q", v.field)
	}
	if v.engineKey != "" {
		if fields[v.engineKey].Type != "select" {
			return fmt.Errorf("expected an engine selector for %q", v.engineKey)
		}
		if version.DependsOnCode == "" {
			version.DependsOnCode = v.engineKey
			fields[v.field] = version
		}
	}
	return nil
}
