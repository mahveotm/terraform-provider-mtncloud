package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
)

type catalogOrderSource struct{ dataSourceBase }

func NewCatalogOrderDataSource() datasource.DataSource { return &catalogOrderSource{} }

func (d *catalogOrderSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_catalog_order"
}

func (d *catalogOrderSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := catalogOrderFields()
	attrs["id"] = schema.Int64Attribute{Optional: true, Computed: true, Description: "Inventory item ID, distinct from the product ID."}
	attrs["name"] = schema.StringAttribute{Optional: true, Computed: true, Description: "Exact inventory name."}
	resp.Schema = schema.Schema{Description: "Reads one catalog inventory item by ID or unique exact name. Missing workflow evidence stays null. Task output is never stored.", Attributes: attrs}
}

func (d *catalogOrderSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	id, _, name := catalogSelector(ctx, req, &resp.Diagnostics, "", false)
	if resp.Diagnostics.HasError() {
		return
	}
	if name != "" {
		rows, err := d.client.ListCatalogOrders(ctx)
		if err != nil {
			opError(&resp.Diagnostics, "List", "Catalog Orders", err)
			return
		}
		for _, r := range rows {
			if r.Name != name {
				continue
			}
			if id != 0 {
				resp.Diagnostics.AddError("Ambiguous catalog order", "Multiple records have this name. Select by inventory ID.")
				return
			}
			id = r.ID
		}
		if id == 0 {
			resp.Diagnostics.AddError("No matching catalog order", "Check the exact name in Catalog Inventory.")
			return
		}
	}
	order, err := d.client.GetCatalogOrder(ctx, id)
	if err != nil {
		opError(&resp.Diagnostics, "Read", "Catalog Order", err)
		return
	}
	if name != "" && order.Name != name {
		resp.Diagnostics.AddError("Catalog order name changed", "Refresh inventory and select by ID.")
		return
	}
	if failure := d.client.CatalogOrderFailure(ctx, order); failure != nil {
		resp.Diagnostics.AddWarning("Catalog order failed", failure.Error())
	}
	for k, v := range catalogOrderRow(*order) {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(k), v)...)
	}
}
