package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

var postgresqlProduct = newDatabaseProduct(client.PostgreSQL, "PostgreSQL")

type postgresqlOrderModel struct {
	DatabaseOrderModel
	Version types.String `tfsdk:"postgresql_version"`
}

func NewPostgreSQLOrderResource() resource.Resource {
	return postgresqlProduct.resource(func() vmOrderModel {
		return &postgresqlOrderModel{DatabaseOrderModel: newDatabaseOrderModel()}
	})
}

func (m *postgresqlOrderModel) request(ctx context.Context, c *client.Client, group, password string) (client.CatalogOrderRequest, error) {
	return m.databaseRequest(ctx, c, group, password, postgresqlProduct, m.Version)
}
