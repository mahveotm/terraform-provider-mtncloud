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

type catalogOrdersSource struct{ dataSourceBase }

func NewCatalogOrdersDataSource() datasource.DataSource { return &catalogOrdersSource{} }

func (d *catalogOrdersSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_catalog_orders"
}

func (d *catalogOrdersSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := catalogSchema{
		"name_regex":       catalogInput("Regular expression for inventory names."),
		"status":           catalogInput("Case-insensitive inventory status, for example ORDERED."),
		"execution_status": catalogInput("Filter by workflow status, excluding records with no execution."),
		"item_id":          schema.Int64Attribute{Optional: true, Description: "Limit to one product ID."},
		"orders":           catalogList(catalogOrderFields(), "Matching catalog inventory items."),
	}
	resp.Schema = schema.Schema{Description: "Lists catalog inventory items sorted by name and ID. An ordered item does not establish that infrastructure is ready.", Attributes: attrs}
}

func (d *catalogOrdersSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	re := catalogFilter(ctx, req, &resp.Diagnostics)
	var status, execution types.String
	var item types.Int64
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("status"), &status)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("execution_status"), &execution)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("item_id"), &item)...)
	if !item.IsNull() && item.ValueInt64() <= 0 {
		resp.Diagnostics.AddError("Invalid item_id", "Use a positive product ID.")
	}
	if resp.Diagnostics.HasError() {
		return
	}
	orders, err := d.client.ListCatalogOrders(ctx)
	if err != nil {
		opError(&resp.Diagnostics, "List", "Catalog Orders", err)
		return
	}
	var rows []catalogRow
	for _, o := range orders {
		if !re.MatchString(o.Name) || (!item.IsNull() && item.ValueInt64() != o.Type.ID) || (!status.IsNull() && !strings.EqualFold(status.ValueString(), o.Status)) {
			continue
		}
		if !execution.IsNull() && (o.Execution == nil || !strings.EqualFold(execution.ValueString(), o.Execution.Status)) {
			continue
		}
		rows = append(rows, catalogOrderRow(o))
	}
	resp.State.Raw = req.Config.Raw
	setCatalogList(ctx, resp, "orders", catalogOrderFields(), rows)
}

func catalogOrderFields() catalogSchema {
	return catalogSchema{
		"id":               catalogNumber("Inventory item ID."),
		"name":             catalogText("Inventory item name."),
		"item_id":          catalogNumber("Product ID at order time."),
		"item_name":        catalogText("Product name at order time."),
		"quantity":         catalogNumber("Quantity ordered."),
		"status":           catalogText("Inventory status."),
		"order_date":       catalogText("Order timestamp."),
		"execution_id":     catalogNumber("Workflow execution ID when reported."),
		"execution_status": catalogText("Workflow status when reported."),
	}
}

func catalogOrderRow(o client.CatalogOrder) catalogRow {
	row := catalogRow{
		"id":               types.Int64Value(o.ID),
		"name":             types.StringValue(o.Name),
		"item_id":          types.Int64Null(),
		"item_name":        optionalString(o.Type.Name),
		"quantity":         maybeInt64(o.Quantity),
		"status":           optionalString(o.Status),
		"order_date":       optionalString(o.OrderDate),
		"execution_id":     types.Int64Null(),
		"execution_status": types.StringNull(),
	}
	if o.Type.ID > 0 {
		row["item_id"] = types.Int64Value(o.Type.ID)
	}
	if o.Execution != nil {
		row["execution_id"] = maybeInt64(o.Execution.ID)
		row["execution_status"] = optionalString(o.Execution.Status)
	}
	return row
}
