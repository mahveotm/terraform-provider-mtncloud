package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type NetworkSubnet struct {
	ID int64 `json:"id"`
}

type Network struct {
	ID                  int64           `json:"id"`
	Name                string          `json:"name"`
	Code                string          `json:"code"`
	DisplayName         string          `json:"displayName"`
	Description         string          `json:"description"`
	CIDR                string          `json:"cidr"`
	Gateway             string          `json:"gateway"`
	DNSPrimary          string          `json:"dnsPrimary"`
	DNSSecondary        string          `json:"dnsSecondary"`
	VlanID              *int64          `json:"vlanId"`
	Status              string          `json:"status"`
	Active              *Flag           `json:"active"`
	Visibility          string          `json:"visibility"`
	Type                ObjectRef       `json:"type"`
	Zone                ObjectRef       `json:"zone"`
	Site                ObjectRef       `json:"site"`
	ZonePool            ObjectRef       `json:"zonePool"`
	Group               ObjectRef       `json:"group"`
	Labels              []string        `json:"labels"`
	DHCPServer          *Flag           `json:"dhcpServer"`
	AssignPublicIP      *Flag           `json:"assignPublicIp"`
	AllowStaticOverride *Flag           `json:"allowStaticOverride"`
	Subnets             []NetworkSubnet `json:"subnets"`
}

type NetworkType struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Code     string `json:"code"`
	Category string `json:"category"`
}

// NetworkInput carries the fields used to create or update a network. The
// reference fields (GroupID/CloudID/TypeID/ResourcePoolID) are only sent on
// create; networks cannot be moved between zones, groups, types, or pools.
type NetworkInput struct {
	Name                string
	GroupID             int64
	CloudID             int64
	TypeID              *int64
	ResourcePoolID      *int64
	Description         string
	Labels              []string
	CIDR                string
	Gateway             string
	DNSPrimary          string
	DNSSecondary        string
	VlanID              *int64
	DHCPServer          *bool
	AssignPublicIP      *bool
	AllowStaticOverride *bool
	Active              *bool
	Visibility          string
}

func networkBody(input NetworkInput, includeRefs bool) map[string]any {
	network := map[string]any{"name": input.Name}
	if includeRefs {
		network["site"] = map[string]any{"id": input.GroupID}
		network["zone"] = map[string]any{"id": input.CloudID}
		if input.TypeID != nil {
			network["type"] = map[string]any{"id": *input.TypeID}
		}
		if input.ResourcePoolID != nil {
			network["zonePool"] = map[string]any{"id": *input.ResourcePoolID}
		}
	}
	if input.Description != "" {
		network["description"] = input.Description
	}
	if input.Labels != nil {
		network["labels"] = input.Labels
	}
	if input.CIDR != "" {
		network["cidr"] = input.CIDR
	}
	if input.Gateway != "" {
		network["gateway"] = input.Gateway
	}
	if input.DNSPrimary != "" {
		network["dnsPrimary"] = input.DNSPrimary
	}
	if input.DNSSecondary != "" {
		network["dnsSecondary"] = input.DNSSecondary
	}
	if input.VlanID != nil {
		network["vlanId"] = *input.VlanID
	}
	if input.DHCPServer != nil {
		network["dhcpServer"] = *input.DHCPServer
	}
	if input.AssignPublicIP != nil {
		network["assignPublicIp"] = *input.AssignPublicIP
	}
	if input.AllowStaticOverride != nil {
		network["allowStaticOverride"] = *input.AllowStaticOverride
	}
	if input.Active != nil {
		network["active"] = *input.Active
	}
	if input.Visibility != "" {
		network["visibility"] = input.Visibility
	}
	return map[string]any{"network": network}
}

func (c *Client) CreateNetwork(ctx context.Context, input NetworkInput) (*Network, error) {
	check := func() error { return c.CheckNetworkPlacement(ctx, input) }
	var response map[string]json.RawMessage
	if err := c.doChecked(ctx, http.MethodPost, "/networks", nil, networkBody(input, true), &response, check); err != nil {
		return nil, err
	}
	return decodeObject[Network](response, "network", 0)
}

func (c *Client) getNetwork(ctx context.Context, id int64) (*Network, error) {
	var response struct {
		Network Network `json:"network"`
	}
	if err := c.get(ctx, fmt.Sprintf("/networks/%d", id), nil, &response); err != nil {
		return nil, err
	}
	if response.Network.ID != id || id <= 0 {
		return nil, fmt.Errorf("expected network %d, got ID %d", id, response.Network.ID)
	}
	if response.Network.Group.ID == 0 && response.Network.Group.Name == "" {
		response.Network.Group = response.Network.Site
	}
	return &response.Network, nil
}

// WaitForNetworkSubnet waits for the subnet ID required by router attachments.
// MTN may report an active network before it publishes its subnet.
func (c *Client) WaitForNetworkSubnet(ctx context.Context, id int64) (*Network, error) {
	for {
		network, err := c.getNetwork(ctx, id)
		if err != nil && !IsNotFound(err) {
			return nil, err
		}
		if err == nil {
			if failedStatus(network.Status) || RemovalPending(network.Status) {
				return nil, fmt.Errorf("network %d entered status %q", id, network.Status)
			}
			for _, subnet := range network.Subnets {
				if subnet.ID > 0 {
					if c.PlacementEnforced() {
						return c.confirmNetwork(ctx, network)
					}
					return network, nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// List responses can omit subnets. Confirm identity and scope again on the detail read.
func (c *Client) GetNetworkByName(ctx context.Context, name string, zoneID, poolID int64) (*Network, error) {
	if name == "" {
		return nil, fmt.Errorf("network name is required")
	}
	filters := map[string]string{"name": name}
	if zoneID > 0 {
		filters["zoneId"] = strconv.FormatInt(zoneID, 10)
	}
	rows, err := inventoryPages(c, ctx, "/networks", "networks", func(n *Network) int64 { return n.ID }, filters)
	if err != nil {
		return nil, err
	}
	matches := func(n Network) bool {
		return n.Name == name && (zoneID == 0 || n.Zone.ID == zoneID) && (poolID == 0 || n.ZonePool.ID == poolID)
	}
	var id int64
	for _, n := range rows {
		if n.Name != name || (zoneID != 0 && n.Zone.ID != 0 && n.Zone.ID != zoneID) || (poolID != 0 && n.ZonePool.ID != 0 && n.ZonePool.ID != poolID) {
			continue
		}
		if zoneID != 0 && n.Zone.ID == 0 || poolID != 0 && n.ZonePool.ID == 0 {
			full, err := c.GetNetwork(ctx, n.ID)
			if err != nil {
				return nil, err
			}
			if full.Name != name || zoneID != 0 && full.Zone.ID == 0 || poolID != 0 && full.ZonePool.ID == 0 {
				return nil, fmt.Errorf("cannot verify scope of network %d", n.ID)
			}
			n = *full
		}
		if !matches(n) {
			continue
		}
		if id != 0 {
			return nil, fmt.Errorf("ambiguous network %q (IDs %d and %d), narrow cloud_id or resource_pool_id or inspect mtncloud_networks", name, id, n.ID)
		}
		id = n.ID
	}
	if id == 0 {
		return nil, &APIError{StatusCode: 404, Message: fmt.Sprintf("network %q not found in selected scope", name)}
	}
	detail, err := c.GetNetwork(ctx, id)
	if err != nil {
		return nil, err
	}
	if detail.ID != id || !matches(*detail) {
		return nil, fmt.Errorf("network %d detail does not match selected name and scope", id)
	}
	return detail, nil
}

func (c *Client) UpdateNetwork(ctx context.Context, id int64, input NetworkInput) (*Network, error) {
	if id <= 0 {
		return nil, fmt.Errorf("invalid network ID %d", id)
	}
	check := func() error {
		if input.CIDR == "" {
			return nil
		}
		existing, err := c.getNetwork(ctx, id)
		if err != nil {
			return err
		}
		if existing.CIDR != input.CIDR {
			return fmt.Errorf("placement policy does not allow changing an existing network CIDR")
		}
		return nil
	}
	var response map[string]json.RawMessage
	if err := c.doChecked(ctx, http.MethodPut, fmt.Sprintf("/networks/%d", id), nil, networkBody(input, false), &response, check); err != nil {
		return nil, err
	}
	return decodeObject[Network](response, "network", id)
}

func (c *Client) DeleteNetwork(ctx context.Context, id int64) error {
	return c.delete(ctx, fmt.Sprintf("/networks/%d", id), nil)
}

func (c *Client) ListNetworkTypes(ctx context.Context) ([]NetworkType, error) {
	var response struct {
		NetworkTypes []NetworkType `json:"networkTypes"`
	}
	if err := c.get(ctx, "/network-types", map[string]string{"max": "500"}, &response); err != nil {
		return nil, err
	}
	return response.NetworkTypes, nil
}

func (c *Client) NetworkTypeByID(ctx context.Context, id int64) (ObjectRef, error) {
	options, err := c.ListNetworkTypes(ctx)
	if err != nil {
		return ObjectRef{}, err
	}
	for _, option := range options {
		if option.ID == id {
			return ObjectRef{ID: id, Name: option.Name, Code: option.Code}, nil
		}
	}
	return ObjectRef{}, fmt.Errorf("unknown network type ID %d", id)
}

func (c *Client) GetNetworkTypeByName(ctx context.Context, nameOrCode string, openstackOnly bool) (*NetworkType, error) {
	types, err := c.ListNetworkTypes(ctx)
	if err != nil {
		return nil, err
	}
	for i := range types {
		networkType := types[i]
		if openstackOnly && !isOpenStackNetworkType(networkType) {
			continue
		}
		if networkType.Name == nameOrCode || networkType.Code == nameOrCode {
			return &networkType, nil
		}
	}
	return nil, &APIError{StatusCode: 404, Message: fmt.Sprintf("network type %q not found", nameOrCode)}
}

func isOpenStackNetworkType(networkType NetworkType) bool {
	return strings.Contains(strings.ToLower(networkType.Category), "openstack") ||
		strings.Contains(strings.ToLower(networkType.Code), "openstack")
}
