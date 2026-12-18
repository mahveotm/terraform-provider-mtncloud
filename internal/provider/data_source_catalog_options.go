package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type catalogOptionsSource struct{ dataSourceBase }

func NewCatalogOptionsDataSource() datasource.DataSource { return &catalogOptionsSource{} }

func (d *catalogOptionsSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_catalog_options"
}

func (d *catalogOptionsSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := catalogSchema{
		"item_id":       schema.Int64Attribute{Optional: true, Computed: true, Description: "Catalog product ID."},
		"item_code":     schema.StringAttribute{Optional: true, Computed: true, Description: "Exact product code."},
		"item_name":     schema.StringAttribute{Optional: true, Computed: true, Description: "Exact product name."},
		"field":         schema.StringAttribute{Required: true, Description: "Form field key, for example plan."},
		"group":         catalogInput("Placement group name. Defaults to the provider group."),
		"resource_pool": catalogInput("Exact project name, ID or pool code. Defaults to the provider resource_pool."),
		"cloud_id":      schema.Int64Attribute{Optional: true, Description: "Cloud in the selected group when placement is ambiguous."},
		"form_values":   schema.MapAttribute{Optional: true, ElementType: types.StringType, Description: "Non-secret select, radio or checkbox dependencies keyed by form field. Values appear in state and GET parameters. Never supply credentials."},
		"options":       catalogList(catalogOptionFields(), "Available choices. An empty list can mean missing context."),
	}
	resp.Schema = schema.Schema{Description: "Reads live choices for a select or radio field. Set exactly one of item_code, item_id or item_name. Options retain MTN form order.", Attributes: attrs}
}

func (d *catalogOptionsSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	id, code, name := catalogSelector(ctx, req, &resp.Diagnostics, "item_", true)
	var cloud types.Int64
	var field, group, pool types.String
	var values types.Map
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("field"), &field)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("group"), &group)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("resource_pool"), &pool)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("cloud_id"), &cloud)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("form_values"), &values)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if cloud.IsNull() && d.defaults != nil && d.defaults.CloudID > 0 {
		cloud = types.Int64Value(d.defaults.CloudID)
	}
	if (!cloud.IsNull() && cloud.ValueInt64() <= 0) || field.ValueString() == "" {
		resp.Diagnostics.AddError("Invalid catalog option selector", "Use a positive cloud ID and a non-empty field name.")
		return
	}
	scope := client.CatalogScope{
		Group:        firstNonEmpty(group.ValueString(), d.defaults.Group),
		ResourcePool: firstNonEmpty(pool.ValueString(), d.defaults.ResourcePool),
		CloudID:      cloud.ValueInt64(),
	}
	if !values.IsNull() {
		resp.Diagnostics.Append(values.ElementsAs(ctx, &scope.Values, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	item, err := d.client.CatalogItemBy(ctx, id, code, name)
	if err != nil {
		opError(&resp.Diagnostics, "Find", "Catalog Item", err)
		return
	}
	options, err := d.client.CatalogOptions(ctx, item.ID, field.ValueString(), scope)
	if err != nil {
		opError(&resp.Diagnostics, "Read", "Catalog Options", err)
		return
	}
	if len(options) == 0 {
		resp.Diagnostics.AddWarning("No catalog choices returned", "Check project placement and dependent form_values before concluding this service is unavailable.")
	}
	resp.State.Raw = req.Config.Raw
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("item_id"), types.Int64Value(item.ID))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("item_code"), optionalString(item.Code))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("item_name"), item.Name)...)
	var rows []catalogRow
	for _, v := range options {
		rows = append(rows, catalogRow{"name": types.StringValue(v.Name), "value": types.StringValue(v.Value)})
	}
	setCatalogList(ctx, resp, "options", catalogOptionFields(), rows)
}

func catalogOptionFields() catalogSchema {
	return catalogSchema{"name": catalogText("Display name."), "value": catalogText("Choice value as a string.")}
}
