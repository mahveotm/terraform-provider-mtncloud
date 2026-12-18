package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

var mariadbProduct = newDatabaseProduct(client.MariaDB, "MariaDB")

type mariadbOrderModel struct {
	DatabaseOrderModel
	Version types.String `tfsdk:"mariadb_version"`
}

func NewMariaDBOrderResource() resource.Resource {
	return mariadbProduct.resource(func() vmOrderModel {
		return &mariadbOrderModel{DatabaseOrderModel: newDatabaseOrderModel()}
	})
}

func (m *mariadbOrderModel) request(ctx context.Context, c *client.Client, group, password string) (client.CatalogOrderRequest, error) {
	return m.databaseRequest(ctx, c, group, password, mariadbProduct, m.Version)
}
