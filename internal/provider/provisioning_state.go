package provider

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

// Both instances and networks accept names at configuration time, but some
// tenants return only IDs on refresh. Preserve an equivalent configured code.
func (r *resourceBase) placementNames(ctx context.Context, group, pool client.ObjectRef, cloudID int64, groupName, poolName *types.String) error {
	if group.Name == "" && group.ID > 0 {
		g, err := r.client.GetGroup(ctx, group.ID)
		if err != nil {
			return err
		}
		if g.ID != group.ID || g.Name == "" {
			return fmt.Errorf("cannot resolve group %d", group.ID)
		}
		group.Name = g.Name
	}
	if group.Name != "" {
		*groupName = types.StringValue(group.Name)
	}
	if pool.ID > 0 && pool.Code == "" {
		pool.Code = fmt.Sprintf("pool-%d", pool.ID)
	}
	// During import there is no prior spelling. Prefer the provider's
	// project code only when it identifies the observed project.
	if poolName.IsNull() && pool.Code != "" && r.defaults != nil && r.defaults.ResourcePool == pool.Code {
		*poolName = types.StringValue(pool.Code)
	}
	if pool.Code != "" && poolName.ValueString() == pool.Code {
		return nil
	}
	if pool.Name == "" && pool.Code != "" && cloudID > 0 && group.ID > 0 {
		pools, err := r.client.ListResourcePools(ctx, cloudID, group.ID)
		if err != nil {
			return err
		}
		for _, p := range pools {
			if (pool.ID > 0 && p.ID == pool.ID) || client.NormalizeResourcePoolID(p.Code) == pool.Code {
				pool.Name = p.Name
				break
			}
		}
	}
	if pool.Name != "" {
		*poolName = types.StringValue(pool.Name)
	} else if pool.Code != "" {
		// A transiently incomplete options list must not turn a stored name into
		// a different replacement-triggering value.
		return fmt.Errorf("cannot resolve project %q in cloud %d and group %d", pool.Code, cloudID, group.ID)
	}
	return nil
}

// Terraform cannot substitute a different spelling for a configured string.
// Never permit a destroy-first move just to switch a project name to its code.
func (r *resourceBase) checkProjectChange(ctx context.Context, old, next types.String, cloud, group int64, code string, d *diag.Diagnostics) {
	if old.Equal(next) || next.IsNull() || old.IsNull() {
		return
	}
	attr := path.Root("resource_pool")
	if next.IsUnknown() {
		d.AddAttributeError(attr, "Unresolved project would force replacement", "Resolve resource_pool before planning a replacement. To keep the current project, omit resource_pool or retain its existing spelling.")
		return
	}
	if cloud <= 0 || group <= 0 || code == "" || code == "pool-0" {
		d.AddAttributeError(attr, "Unknown existing project", "Refresh the resource and verify its project before changing resource_pool.")
		return
	}
	target, err := r.client.GetResourcePool(ctx, next.ValueString(), &client.Group{ID: group, CloudIDs: []int64{cloud}})
	if err != nil {
		opError(d, "Resolve", "Project Change", err)
		return
	}
	if target.ProvisioningCode() == code {
		d.AddAttributeError(attr, "Equivalent project would force replacement", fmt.Sprintf("Both values identify project %s. Keep resource_pool = %q or omit resource_pool to retain the imported placement.", code, old.ValueString()))
	}
}

func referenceName(prior types.String, ref client.ObjectRef) types.String {
	if prior.ValueString() != "" && (prior.ValueString() == ref.Name || prior.ValueString() == ref.Code || prior.ValueString() == strconv.FormatInt(ref.ID, 10)) {
		return prior
	}
	return optionalString(firstNonEmpty(ref.Name, ref.Code))
}

// Keep the configured order for unordered API results. An empty remote list
// should not turn an omitted optional argument into an explicit empty list.
func observedList(ctx context.Context, prior types.List, values []string) (types.List, diag.Diagnostics) {
	before := stringList(ctx, prior)
	slices.Sort(before)
	values = slices.Clone(values)
	slices.Sort(values)
	if slices.Equal(before, values) && !prior.IsUnknown() {
		return prior, nil
	}
	return types.ListValueFrom(ctx, types.StringType, append([]string{}, values...))
}

func observedLabels(ctx context.Context, prior, all types.List, defaults, remote []string) (types.List, types.List, diag.Diagnostics) {
	var managed []string
	explicit := stringList(ctx, prior)
	for _, label := range remote {
		if !slices.Contains(defaults, label) || slices.Contains(explicit, label) {
			managed = append(managed, label)
		}
	}
	labels, d := observedList(ctx, prior, managed)
	if all.IsNull() {
		all = types.ListValueMust(types.StringType, nil)
	}
	effective, more := observedList(ctx, all, remote)
	d.Append(more...)
	return labels, effective, d
}
