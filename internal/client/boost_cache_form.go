package client

import (
	"context"
	"fmt"
	"strings"
)

const BoostCacheCode = "Valkey01"

// BoostCacheInput is transient. Never log it or persist it in Terraform state.
type BoostCacheInput struct {
	Group, ResourcePool, Name, Plan             string
	ValkeyVersion, AdminUsername, AdminPassword string
	CloudID, NetworkID, RootVolumeSize          int64
}

func (c *Client) BoostCacheOrder(ctx context.Context, in BoostCacheInput) (CatalogOrderRequest, error) {
	if strings.TrimSpace(in.AdminUsername) == "" || strings.TrimSpace(in.AdminPassword) == "" {
		return CatalogOrderRequest{}, fmt.Errorf("the cache order requires admin credentials")
	}
	order, err := c.catalogVMOrder(ctx, BoostCacheCode, "valkeyVersion", CatalogVMInput{
		Group: in.Group, ResourcePool: in.ResourcePool, Name: in.Name, Plan: in.Plan, Version: in.ValkeyVersion,
		CloudID: in.CloudID, NetworkID: in.NetworkID, RootVolumeSize: in.RootVolumeSize,
	})
	if err != nil {
		return CatalogOrderRequest{}, err
	}
	order.Values["adminUsername"] = in.AdminUsername
	order.Values["adminPassword"] = catalogPassword(in.AdminPassword)
	return order, nil
}
