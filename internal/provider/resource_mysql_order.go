package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

var mysqlProduct = newDatabaseProduct(client.MySQL, "MySQL")

type mysqlOrderModel struct {
	DatabaseOrderModel
	Version types.String `tfsdk:"mysql_version"`
}

func NewMySQLOrderResource() resource.Resource {
	return mysqlProduct.resource(func() vmOrderModel {
		return &mysqlOrderModel{DatabaseOrderModel: newDatabaseOrderModel()}
	})
}

func (m *mysqlOrderModel) request(ctx context.Context, c *client.Client, group, password string) (client.CatalogOrderRequest, error) {
	return m.databaseRequest(ctx, c, group, password, mysqlProduct, m.Version)
}
