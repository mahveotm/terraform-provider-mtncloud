package client

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

const BoostCacheCode = "Valkey01"

// BoostCacheInput is transient. Never log it or persist it in Terraform state.
type BoostCacheInput struct {
	Group, ResourcePool, Name, Plan             string
	ValkeyVersion, AdminUsername, AdminPassword string
	CloudID, NetworkID, RootVolumeSize          int64
}

// BoostCacheOrder resolves placement and the form's own plan IDs. The VM
// wizard can use different IDs for the same plan. The order is bound to the
// selected product before submitting it through the shared catalog client.
func (c *Client) BoostCacheOrder(ctx context.Context, in BoostCacheInput) (CatalogOrderRequest, error) {
	var empty CatalogOrderRequest
	if in.NetworkID <= 0 || in.RootVolumeSize <= 0 || in.CloudID < 0 {
		return empty, fmt.Errorf("the cache order requires a positive network ID and root disk size in GiB, and a positive cloud ID if specified")
	}
	for _, v := range []string{in.ResourcePool, in.Name, in.Plan, in.ValkeyVersion, in.AdminUsername, in.AdminPassword} {
		if strings.TrimSpace(v) == "" {
			return empty, fmt.Errorf("the cache order requires a project, name, plan, Valkey version and admin credentials")
		}
	}
	group, cloud, pool, err := c.catalogPlacement(ctx, CatalogScope{Group: in.Group, CloudID: in.CloudID, ResourcePool: in.ResourcePool})
	if err != nil {
		return empty, err
	}
	if pool == nil || pool.ID <= 0 || pool.ProvisioningCode() != fmt.Sprintf("pool-%d", pool.ID) {
		return empty, fmt.Errorf("cannot verify Boost Cache project ID and provisioning code")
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

	if err := c.checkCacheName(ctx, in.Name, pool.ID); err != nil {
		return empty, err
	}
	item, err := c.CatalogItemBy(ctx, 0, BoostCacheCode, "")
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
					return "", fmt.Errorf("duplicate Boost Cache field %q", key)
				}
				f = field
			}
		}
		if f.ID <= 0 || f.Type != "select" {
			return "", fmt.Errorf("missing Boost Cache selector %q", key)
		}
		opts, err := c.readCatalogOptions(ctx, item.ID, f, map[string]string{
			"group-vpn": groupID, "cloud": cloudID, "resourcepool": poolCode, "config.customOptions.resourcepool": poolCode,
		})
		if err != nil {
			return "", err
		}
		var value string
		for _, opt := range opts {
			if opt.Name == selector || opt.Value == selector {
				if value != "" && value != opt.Value {
					return "", fmt.Errorf("ambiguous Boost Cache %s, use a unique option value", key)
				}
				value = opt.Value
			}
		}
		if value == "" {
			return "", fmt.Errorf("the selected %s is unavailable in this project. Check mtncloud_catalog_options", key)
		}
		return value, nil
	}
	plan, err := choice("plan", in.Plan)
	if err != nil {
		return empty, err
	}
	planID, err := strconv.ParseInt(plan, 10, 64)
	if err != nil || planID <= 0 {
		return empty, fmt.Errorf("the Boost Cache plan has no valid numeric catalog ID")
	}
	version, err := choice("valkeyVersion", in.ValkeyVersion)
	if err != nil {
		return empty, err
	}
	return CatalogOrderRequest{Code: BoostCacheCode, ProductID: item.ID, Values: map[string]any{
		"group-vpn": groupID, "cloud": cloudID, "resourcepool": poolCode,
		"name": in.Name, "plan": planID, "valkeyVersion": version,
		"adminUsername": in.AdminUsername, "adminPassword": catalogPassword(in.AdminPassword),
		"volumes":  []any{map[string]any{"name": "root", "rootVolume": true, "size": in.RootVolumeSize}},
		"networks": []any{map[string]any{"primaryInterface": true, "network": map[string]string{"id": fmt.Sprintf("network-%d", net.ID)}}},
	}}, nil
}

// A same-name VM is grounds to stop and investigate, never proof of ownership.
func (c *Client) checkCacheName(ctx context.Context, name string, project int64) error {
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
