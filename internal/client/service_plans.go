package client

import (
	"context"
	"fmt"
	"strconv"
)

type ServicePlan struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Code       string `json:"code"`
	MaxCPU     *int64 `json:"maxCpu"`
	MaxCores   *int64 `json:"maxCores"`
	MaxMemory  *int64 `json:"maxMemory"`
	MaxStorage *int64 `json:"maxStorage"`
}

// OpenStack plan IDs belong to a project, even when names are identical.
// Keep the unscoped option source only for data sources without a pool.
func (c *Client) ListServicePlans(ctx context.Context, zoneID, layoutID, groupID int64, poolCode string) ([]ServicePlan, error) {
	query := map[string]string{
		"zoneId":   strconv.FormatInt(zoneID, 10),
		"layoutId": strconv.FormatInt(layoutID, 10),
		"siteId":   strconv.FormatInt(groupID, 10),
	}
	var response struct {
		Data  []ServicePlan `json:"data"`
		Plans []ServicePlan `json:"plans"`
	}
	path := "/options/servicePlans"
	if poolCode != "" {
		poolCode = NormalizeResourcePoolID(poolCode)
		if poolCode == "" || zoneID <= 0 || layoutID <= 0 || groupID <= 0 {
			return nil, fmt.Errorf("project service plans require a cloud, group, layout and resource pool")
		}
		path = "/instances/service-plans"
		query["resourcePoolId"] = poolCode
	}
	if err := c.get(ctx, path, query, &response); err != nil {
		return nil, err
	}
	plans := response.Data
	if poolCode != "" {
		plans = response.Plans
	}
	if poolCode != "" {
		for i := range plans {
			if cores := plans[i].MaxCores; cores != nil && *cores > 0 {
				plans[i].MaxCPU = cores
			}
		}
	}
	return plans, nil
}

func (c *Client) GetServicePlan(ctx context.Context, name string, zoneID, layoutID, groupID int64, poolCode string) (*ServicePlan, error) {
	plans, err := c.ListServicePlans(ctx, zoneID, layoutID, groupID, poolCode)
	if err != nil {
		return nil, err
	}
	for _, plan := range plans {
		if plan.ID > 0 && name != "" && (plan.Name == name || plan.Code == name || strconv.FormatInt(plan.ID, 10) == name) {
			return &plan, nil
		}
	}
	msg := fmt.Sprintf("service plan %q not found", name)
	if poolCode != "" {
		msg += " in " + poolCode
	} else {
		msg += "; set resource_pool to look up project-specific plans"
	}
	return nil, &APIError{StatusCode: 404, Message: msg}
}
