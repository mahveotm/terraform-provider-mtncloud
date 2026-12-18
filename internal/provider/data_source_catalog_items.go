package provider

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type catalogItemsSource struct{ dataSourceBase }

func NewCatalogItemsDataSource() datasource.DataSource { return &catalogItemsSource{} }

func (d *catalogItemsSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_catalog_items"
}

func (d *catalogItemsSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := catalogSchema{
		"name_regex": catalogInput("Regular expression applied to product names."),
		"type":       catalogInput("Product type, for example workflow."),
		"items":      catalogList(catalogItemFields(), "Matching catalog products."),
	}
	resp.Schema = schema.Schema{Description: "Lists visible MTN catalog products in name and ID order. Codes and enabled flags can be unavailable to customer-only logins.", Attributes: attrs}
}

func (d *catalogItemsSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	re := catalogFilter(ctx, req, &resp.Diagnostics)
	var kind types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("type"), &kind)...)
	if resp.Diagnostics.HasError() {
		return
	}
	items, err := d.client.ListCatalogItems(ctx)
	if err != nil {
		opError(&resp.Diagnostics, "List", "Catalog Items", err)
		return
	}
	var rows []catalogRow
	for _, i := range items {
		if re.MatchString(i.Name) && (kind.IsNull() || strings.EqualFold(kind.ValueString(), i.Type)) {
			rows = append(rows, catalogItemRow(i))
		}
	}
	resp.State.Raw = req.Config.Raw
	setCatalogList(ctx, resp, "items", catalogItemFields(), rows)
}

func catalogItemFields() catalogSchema {
	return catalogSchema{
		"id":             catalogNumber("Product ID."),
		"name":           catalogText("Current product name."),
		"code":           catalogText("Product code when visible."),
		"type":           catalogText("Catalog item type."),
		"context":        catalogText("Order target context."),
		"description":    catalogText("Product description."),
		"featured":       catalogBool("Whether MTN features this item."),
		"enabled":        catalogBool("Whether the product is enabled, when reported."),
		"form_type":      catalogText("Form representation used by MTN."),
		"allow_quantity": catalogBool("Whether the product supports quantity selection."),
	}
}

func catalogItemRow(i client.CatalogItem) catalogRow {
	return catalogRow{
		"id":             types.Int64Value(i.ID),
		"code":           optionalString(i.Code),
		"name":           types.StringValue(i.Name),
		"type":           optionalString(i.Type),
		"context":        optionalString(i.Context),
		"description":    optionalString(i.Description),
		"featured":       maybeBool(i.Featured),
		"enabled":        maybeBool(i.Enabled),
		"form_type":      optionalString(i.FormType),
		"allow_quantity": maybeBool(i.AllowQuantity),
	}
}
