package client

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// InstanceSecurityGroups reads effective membership. The provisioning config
// can still contain the groups from creation after an in-place change.
func (c *Client) InstanceSecurityGroups(ctx context.Context, id int64) ([]string, error) {
	var result struct {
		Groups []ObjectRef `json:"securityGroups"`
	}
	if err := c.get(ctx, fmt.Sprintf("/instances/%d/security-groups", id), nil, &result); err != nil {
		return nil, err
	}
	if result.Groups == nil {
		return nil, fmt.Errorf("instance %d response missing securityGroups", id)
	}
	var names []string
	for _, g := range result.Groups {
		if g.Name == "" {
			return nil, fmt.Errorf("missing name for security group %d on instance %d", g.ID, id)
		}
		if !defaultGroup(g.Name) {
			names = append(names, g.Name)
		}
	}
	return names, nil
}

func defaultGroup(name string) bool {
	return strings.EqualFold(name, "default") || strings.HasSuffix(strings.ToLower(name), "-default-sg")
}

// ResolveInstanceGroups resolves the full replacement list before any writes.
// The project default must remain attached, even with a custom primary group.
func (c *Client) ResolveInstanceGroups(ctx context.Context, cloudID int64, pool string, names []string) ([]int64, error) {
	poolID, err := strconv.ParseInt(strings.TrimPrefix(pool, "pool-"), 10, 64)
	if err != nil || poolID <= 0 || cloudID <= 0 {
		return nil, fmt.Errorf("cannot resolve security groups without a cloud and project ID")
	}
	var options struct {
		Data []ObjectRef `json:"data"`
	}
	q := map[string]string{"zoneId": strconv.FormatInt(cloudID, 10), "poolId": strconv.FormatInt(poolID, 10)}
	if err := c.get(ctx, "/options/zoneSecurityGroup", q, &options); err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(names)+1)
	for _, name := range append([]string{"default"}, names...) {
		var id int64
		for _, g := range options.Data {
			if g.Name != name && (name != "default" || !defaultGroup(g.Name)) {
				continue
			}
			if id != 0 && id != g.ID {
				return nil, fmt.Errorf("ambiguous security group %q in %s", name, pool)
			}
			id = g.ID
		}
		if id <= 0 {
			return nil, fmt.Errorf("security group %q not found in %s", name, pool)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (c *Client) SetInstanceSecurityGroups(ctx context.Context, id int64, ids []int64) error {
	return c.post(ctx, fmt.Sprintf("/instances/%d/security-groups", id), map[string]any{"securityGroupIds": ids}, nil)
}
