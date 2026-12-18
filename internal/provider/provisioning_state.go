package provider

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/diag"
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
