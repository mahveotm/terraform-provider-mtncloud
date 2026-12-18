package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type networkPeeringDataSource struct{ dataSourceBase }

func NewNetworkPeeringDataSource() datasource.DataSource { return &networkPeeringDataSource{} }
func (r *networkPeeringDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network_peering"
}
func (r *networkPeeringDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Reads the visible networks and routers in an MTN peering group from network labels. Labels do not identify the design or hub.", Attributes: map[string]schema.Attribute{
		"id":          schema.StringAttribute{Computed: true, Description: "Peering group name."},
		"name":        schema.StringAttribute{Required: true, Description: "Exact peering group name."},
		"router_ids":  schema.SetAttribute{Computed: true, ElementType: types.Int64Type, Description: "IDs of visible routers attached to member networks."},
		"network_ids": schema.SetAttribute{Computed: true, ElementType: types.Int64Type, Description: "IDs of visible networks labelled for this group."},
	}}
}
func (r *networkPeeringDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m struct {
		ID       types.String `tfsdk:"id"`
		Name     types.String `tfsdk:"name"`
		Routers  types.Set    `tfsdk:"router_ids"`
		Networks types.Set    `tfsdk:"network_ids"`
	}
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ids, nets, err := r.client.GetPeering(ctx, m.Name.ValueString())
	if err != nil {
		opError(&resp.Diagnostics, "Read", "Network Peering", err)
		return
	}
	if len(nets) == 0 {
		resp.Diagnostics.AddError("Peering group missing", "No visible networks have the label pcx-group:"+m.Name.ValueString())
		return
	}
	m.ID = m.Name
	m.Routers, _ = types.SetValueFrom(ctx, types.Int64Type, ids)
	m.Networks, _ = types.SetValueFrom(ctx, types.Int64Type, nets)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
