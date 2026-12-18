package client

import (
	"context"
	"fmt"
	"strconv"
)

type SecurityGroup struct {
	ExternalID string
	Locations  []struct {
		ExternalID, Status string
		ZonePool           ObjectRef
	}
	ID          int64               `json:"id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Active      *Flag               `json:"active"`
	Enabled     *Flag               `json:"enabled"`
	Rules       []SecurityGroupRule `json:"rules"`
}

type SecurityGroupRule struct {
	ExternalID           string
	ID                   int64  `json:"id"`
	Name                 string `json:"name"`
	Direction            string `json:"direction"`
	Policy               string `json:"policy"`
	Protocol             string `json:"protocol"`
	PortRange            string `json:"portRange"`
	DestinationPortRange string `json:"destinationPortRange"`
	SourceType           string `json:"sourceType"`
	Source               string `json:"source"`
	DestinationType      string `json:"destinationType"`
	Destination          string `json:"destination"`
	Ethertype            string `json:"ethertype"`
	Priority             *int64 `json:"priority"`
	Enabled              *Flag  `json:"enabled"`
}

type SecurityGroupRuleInput struct {
	Name                 string
	Direction            string
	Policy               string
	Protocol             string
	PortRange            string
	DestinationPortRange string
	SourceType           string
	Source               string
	DestinationType      string
	Destination          string
	Ethertype            string
	Priority             *int64
	Enabled              *bool
}

type SecurityGroupInput struct {
	Name, Description       string
	Active                  bool
	CloudID, ResourcePoolID int64
}

func (c *Client) CreateSecurityGroup(ctx context.Context, in SecurityGroupInput) (*SecurityGroup, error) {
	fields := map[string]any{"name": in.Name, "active": in.Active}
	if in.Description != "" {
		fields["description"] = in.Description
	}
	if in.ResourcePoolID > 0 {
		fields["zoneId"] = in.CloudID
		fields["customOptions"] = map[string]any{"resourcePoolId": in.ResourcePoolID}
	}
	group, err := createObj[SecurityGroup](c, ctx, "/security-groups", "securityGroup", map[string]any{"securityGroup": fields})
	if err != nil {
		return nil, err
	}
	if group.ID <= 0 {
		return nil, fmt.Errorf("security group creation returned no valid ID")
	}
	return c.ensureSecurityGroupActive(ctx, group, in.Active)
}

// Some releases ignore active on create or reset it on a metadata update.
// Return the last known group even on failure so Terraform can track its ID.
func (c *Client) ensureSecurityGroupActive(ctx context.Context, group *SecurityGroup, active bool) (*SecurityGroup, error) {
	if group.Active != nil && bool(*group.Active) == active {
		return group, nil
	}
	path := fmt.Sprintf("/security-groups/%d", group.ID)
	if err := c.put(ctx, path, map[string]any{"securityGroup": map[string]any{"active": active}}, nil); err != nil {
		return group, err
	}
	current, err := c.GetSecurityGroup(ctx, group.ID)
	if err != nil {
		return group, err
	}
	if current.Active == nil || bool(*current.Active) != active {
		return current, fmt.Errorf("security group %d did not confirm active=%t after update", group.ID, active)
	}
	return current, nil
}

func (c *Client) GetSecurityGroup(ctx context.Context, id int64) (*SecurityGroup, error) {
	var response struct {
		SecurityGroup SecurityGroup `json:"securityGroup"`
	}
	if err := c.get(ctx, fmt.Sprintf("/security-groups/%d", id), nil, &response); err != nil {
		return nil, err
	}
	if response.SecurityGroup.ID != id {
		return nil, fmt.Errorf("security group response did not contain requested ID %d", id)
	}
	return &response.SecurityGroup, nil
}

func (c *Client) GetSecurityGroupByName(ctx context.Context, name string, poolID int64) (*SecurityGroup, error) {
	if name == "" {
		return nil, fmt.Errorf("security group name is required")
	}
	rows, err := inventoryPages(c, ctx, "/security-groups", "securityGroups", func(g *SecurityGroup) int64 { return g.ID }, map[string]string{"name": name})
	if err != nil {
		return nil, err
	}
	var match *SecurityGroup
	for i := range rows {
		g := &rows[i]
		if g.Name != name {
			continue
		}
		if poolID != 0 {
			found := false
			incomplete := len(g.Locations) == 0
			for _, loc := range g.Locations {
				if loc.ZonePool.ID <= 0 {
					incomplete = true
				}
				if loc.ZonePool.ID == poolID {
					found = true
					break
				}
			}
			if !found && incomplete {
				return nil, fmt.Errorf("cannot verify project for security group %d", g.ID)
			}
			if !found {
				continue
			}
		}
		if match != nil {
			return nil, fmt.Errorf("ambiguous security group %q (IDs %d and %d), select a unique resource_pool_id", name, match.ID, g.ID)
		}
		match = g
	}
	if match == nil {
		return nil, &APIError{StatusCode: 404, Message: fmt.Sprintf("security group %q not found in selected scope", name)}
	}
	return match, nil
}

func (c *Client) UpdateSecurityGroup(ctx context.Context, id int64, in SecurityGroupInput) (*SecurityGroup, error) {
	payload := map[string]any{"securityGroup": map[string]any{"name": in.Name, "description": in.Description, "active": in.Active}}
	if err := c.put(ctx, fmt.Sprintf("/security-groups/%d", id), payload, nil); err != nil {
		return nil, err
	}
	group, err := c.GetSecurityGroup(ctx, id)
	if err != nil {
		return nil, err
	}
	return c.ensureSecurityGroupActive(ctx, group, in.Active)
}

func (c *Client) DeleteSecurityGroup(ctx context.Context, id int64) error {
	return c.delete(ctx, fmt.Sprintf("/security-groups/%d", id), nil)
}

func (c *Client) CreateSecurityGroupRule(ctx context.Context, securityGroupID int64, input SecurityGroupRuleInput) (*SecurityGroupRule, error) {
	var response struct {
		Rule SecurityGroupRule `json:"rule"`
	}
	if err := c.post(ctx, fmt.Sprintf("/security-groups/%d/rules", securityGroupID), mapRulePayload(input), &response); err != nil {
		return nil, err
	}
	return &response.Rule, nil
}

func (c *Client) DeleteSecurityGroupRule(ctx context.Context, securityGroupID, ruleID int64) error {
	return c.delete(ctx, fmt.Sprintf("/security-groups/%d/rules/%d", securityGroupID, ruleID), nil)
}

func (c *Client) GetSecurityGroupRule(ctx context.Context, securityGroupID, ruleID int64) (*SecurityGroupRule, error) {
	sg, err := c.GetSecurityGroup(ctx, securityGroupID)
	if err != nil {
		return nil, err
	}
	for _, rule := range sg.Rules {
		if rule.ID == ruleID {
			return &rule, nil
		}
	}
	return nil, &APIError{StatusCode: 404, Message: fmt.Sprintf("security group rule %d not found", ruleID)}
}

func ParseRuleImportID(value string) (int64, int64, error) {
	for _, sep := range []string{":", "/"} {
		for i, char := range value {
			if string(char) != sep {
				continue
			}
			sgID, err := strconv.ParseInt(value[:i], 10, 64)
			if err != nil {
				return 0, 0, err
			}
			ruleID, err := strconv.ParseInt(value[i+1:], 10, 64)
			if err != nil {
				return 0, 0, err
			}
			return sgID, ruleID, nil
		}
	}
	return 0, 0, fmt.Errorf("expected import ID in <security_group_id>:<rule_id> format")
}

func mapRulePayload(input SecurityGroupRuleInput) map[string]any {
	rule := map[string]any{"ruleType": "customRule"}
	if input.Name != "" {
		rule["name"] = input.Name
	}
	if input.Direction != "" {
		rule["direction"] = input.Direction
	}
	if input.Policy != "" {
		rule["policy"] = input.Policy
	}
	if input.Protocol != "" {
		rule["protocol"] = input.Protocol
	}
	if input.PortRange != "" {
		rule["portRange"] = input.PortRange
	}
	if input.DestinationPortRange != "" {
		rule["destinationPortRange"] = input.DestinationPortRange
	}
	if input.SourceType != "" {
		rule["sourceType"] = input.SourceType
	}
	if input.Source != "" {
		rule["source"] = input.Source
	}
	if input.DestinationType != "" {
		rule["destinationType"] = input.DestinationType
	}
	if input.Destination != "" {
		rule["destination"] = input.Destination
	}
	if input.Ethertype != "" {
		rule["ethertype"] = input.Ethertype
	}
	if input.Priority != nil {
		rule["priority"] = *input.Priority
	}
	if input.Enabled != nil {
		rule["enabled"] = *input.Enabled
	}
	return map[string]any{"rule": rule}
}
