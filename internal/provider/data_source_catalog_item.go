package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type catalogItemSource struct{ dataSourceBase }

func NewCatalogItemDataSource() datasource.DataSource { return &catalogItemSource{} }

func (d *catalogItemSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_catalog_item"
}

func (d *catalogItemSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := catalogItemFields()
	attrs["id"] = schema.Int64Attribute{Optional: true, Computed: true, Description: "Product ID."}
	attrs["name"] = schema.StringAttribute{Optional: true, Computed: true, Description: "Exact product name."}
	attrs["code"] = schema.StringAttribute{Optional: true, Computed: true, Description: "Exact product code, preferred across product renames."}
	attrs["inputs"] = catalogList(catalogInputFields(), "Named fields ordered by display order and field name.")
	resp.Schema = schema.Schema{Description: "Reads a catalog product and its live input rules by exactly one of id, code or name. Defaults and workflow configuration are excluded.", Attributes: attrs}
}

func (d *catalogItemSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	id, code, name := catalogSelector(ctx, req, &resp.Diagnostics, "", true)
	if resp.Diagnostics.HasError() {
		return
	}
	item, err := d.client.CatalogItemBy(ctx, id, code, name)
	if err != nil {
		opError(&resp.Diagnostics, "Find", "Catalog Item", err)
		return
	}
	fields, err := d.client.CatalogFields(ctx, item.ID)
	if err != nil {
		opError(&resp.Diagnostics, "Read", "Catalog Form", err)
		return
	}
	for k, v := range catalogItemRow(*item) {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(k), v)...)
	}
	var rows []catalogRow
	for _, f := range fields {
		rows = append(rows, catalogInputRow(f))
	}
	setCatalogList(ctx, resp, "inputs", catalogInputFields(), rows)
}

func catalogInputFields() catalogSchema {
	return catalogSchema{
		"id":              catalogNumber("Option type ID for this form."),
		"name":            catalogText("Field key."),
		"label":           catalogText("Display label."),
		"type":            catalogText("Form widget type."),
		"required":        catalogBool("Static required flag."),
		"hidden":          catalogBool("Hidden by the form."),
		"locked":          catalogBool("Locked by the form."),
		"no_blank":        catalogBool("Whether the form disallows a blank choice."),
		"required_when":   catalogText("Conditional requirement expression."),
		"visible_when":    catalogText("Conditional visibility expression."),
		"depends_on_code": catalogText("Upstream field expression used to populate choices."),
		"pattern":         catalogText("MTN validation pattern."),
		"min":             catalogNumber("Minimum allowed value."),
		"max":             catalogNumber("Maximum allowed value."),
	}
}

func catalogInputRow(f client.CatalogField) catalogRow {
	return catalogRow{
		"id":              types.Int64Value(f.ID),
		"name":            types.StringValue(f.FieldName),
		"label":           optionalString(f.FieldLabel),
		"type":            types.StringValue(f.Type),
		"required":        maybeBool(f.Required),
		"hidden":          maybeBool(f.IsHidden),
		"locked":          maybeBool(f.IsLocked),
		"no_blank":        maybeBool(f.NoBlank),
		"required_when":   optionalString(f.RequireOnCode),
		"visible_when":    optionalString(f.VisibleOnCode),
		"depends_on_code": optionalString(f.DependsOnCode),
		"pattern":         optionalString(f.VerifyPattern),
		"min":             maybeInt64(f.MinVal),
		"max":             maybeInt64(f.MaxVal),
	}
}
