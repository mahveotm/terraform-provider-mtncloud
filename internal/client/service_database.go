package client

import (
	"context"
	"fmt"
	"strings"
)

const MongoCode = "MongoDBINST01"
const ManagedDBCode = "MDBS001"

func (c *Client) MongoOrder(ctx context.Context, in CatalogVMInput, user, password string, cidrs []string) (CatalogOrderRequest, error) {
	hosts, err := DatabaseHosts(cidrs)
	if err != nil {
		return CatalogOrderRequest{}, err
	}
	if strings.TrimSpace(user) == "" || strings.TrimSpace(password) == "" {
		return CatalogOrderRequest{}, fmt.Errorf("MongoDB requires administrator credentials")
	}
	order, err := c.catalogVMOrder(ctx, MongoCode, "mongodbVersion", in)
	if err != nil {
		return CatalogOrderRequest{}, err
	}
	v := order.Values
	v["adminUsername"] = user
	v["adminPassword"] = catalogPassword(password)
	v["enableAuth"] = true
	// The form can default to a role label absent from the option values.
	// No database user is ordered, so select the least privileged role.
	v["mongoUserRole"] = "read"
	v["requireSSL"] = true
	v["hostCIDRs"] = hosts
	v["initReplicaSet"] = false
	v["autoSecurityUpdates"] = true
	return order, nil
}

func (c *Client) ManagedDatabaseOrder(ctx context.Context, in CatalogVMInput, engine, user, password string, nodes int64) (CatalogOrderRequest, error) {
	var empty CatalogOrderRequest
	version := map[string]string{"mysql": "mysqlVersion", "postgres": "pgVersion"}[engine]
	if version == "" || nodes < 1 || nodes == 2 || len(in.SecurityGroups) == 0 || strings.TrimSpace(password) == "" || strings.TrimSpace(user) == "" {
		return empty, fmt.Errorf("verify engine, group membership, credentials and node count (two nodes unsupported)")
	}
	apps, err := c.ListApps(ctx)
	if err != nil {
		return empty, fmt.Errorf("cannot check application name availability")
	}
	for _, app := range apps {
		if strings.EqualFold(app.Name, in.Name) {
			return empty, fmt.Errorf("application name already in use")
		}
	}
	order, err := c.catalogVMOrder(ctx, ManagedDBCode, version, in)
	if err != nil {
		return empty, err
	}
	v := order.Values
	v["db_engine"] = engine
	v["adminUsername"] = user
	v["adminPassword"] = catalogPassword(password)
	v["no_nodes"] = nodes
	return order, nil
}
