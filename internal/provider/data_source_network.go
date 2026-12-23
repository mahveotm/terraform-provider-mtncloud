package provider

import (
	"context"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &networkDataSource{}
var _ datasource.DataSourceWithConfigure = &networkDataSource{}

type networkDataSource struct {
	dataSourceBase
}

type networkDataSourceModel struct {
	ID             types.String `tfsdk:"id"`
	Name           types.String `tfsdk:"name"`
	Code           types.String `tfsdk:"code"`
	CIDR           types.String `tfsdk:"cidr"`
	Gateway        types.String `tfsdk:"gateway"`
	Status         types.String `tfsdk:"status"`
	TypeID         types.Int64  `tfsdk:"type_id"`
	ResourcePoolID types.Int64  `tfsdk:"resource_pool_id"`
	CloudID        types.Int64  `tfsdk:"cloud_id"`
	SubnetIDs      types.Set    `tfsdk:"subnet_ids"`
}

func NewNetworkDataSource() datasource.DataSource {
	return &networkDataSource{}
}

func (d *networkDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network"
}

func (d *networkDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dschema.Schema{
		Description: "Looks up an MTN Cloud network by name. For router gateways, use `mtncloud_external_network`.",
		Attributes: map[string]dschema.Attribute{
			"subnet_ids":       dschema.SetAttribute{Computed: true, ElementType: types.Int64Type, Description: "Subnet IDs belonging to this network. Use the intended subnet IDs in `mtncloud_router.internal_subnet_ids`."},
			"id":               dschema.StringAttribute{Computed: true, Description: "Numeric identifier of the network."},
			"name":             dschema.StringAttribute{Required: true, Description: "Name of the network to look up."},
			"code":             dschema.StringAttribute{Computed: true, Description: "Code of the network."},
			"cidr":             dschema.StringAttribute{Computed: true, Description: "CIDR block of the network."},
			"gateway":          dschema.StringAttribute{Computed: true, Description: "Gateway address of the network."},
			"status":           dschema.StringAttribute{Computed: true, Description: "Current status of the network."},
			"type_id":          dschema.Int64Attribute{Computed: true, Description: "ID of the network type."},
			"resource_pool_id": dschema.Int64Attribute{Optional: true, Computed: true, Description: "Numeric project ID. Supply this explicitly to limit the lookup to one project. The provider project does not filter this lookup. Returns the matched network’s project ID when available."},
			"cloud_id":         dschema.Int64Attribute{Optional: true, Computed: true, Description: "Cloud ID. Defaults to the provider’s `cloud_id`. Returns the matched network’s cloud ID when available."},
		},
	}
}

func (d *networkDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data networkDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if (!data.CloudID.IsNull() && data.CloudID.ValueInt64() <= 0) || (!data.ResourcePoolID.IsNull() && data.ResourcePoolID.ValueInt64() <= 0) {
		resp.Diagnostics.AddError("Invalid network scope", "cloud_id and resource_pool_id must be positive when specified.")
		return
	}
	if data.CloudID.IsNull() && d.defaults != nil && d.defaults.CloudID > 0 {
		data.CloudID = types.Int64Value(d.defaults.CloudID)
	}
	network, err := d.client.GetNetworkByName(ctx, data.Name.ValueString(), data.CloudID.ValueInt64(), data.ResourcePoolID.ValueInt64())
	if err != nil {
		resp.Diagnostics.AddError("Read MTN Cloud Network Failed", err.Error())
		return
	}
	data.ResourcePoolID = int64ValueOrNull(network.ZonePool.ID)
	subnetIDs := make([]int64, 0, len(network.Subnets))
	for _, subnet := range network.Subnets {
		subnetIDs = append(subnetIDs, subnet.ID)
	}
	subnets, diags := types.SetValueFrom(ctx, types.Int64Type, subnetIDs)
	resp.Diagnostics.Append(diags...)
	data.SubnetIDs = subnets

	data.ID = types.StringValue(strconv.FormatInt(network.ID, 10))
	data.Code = optionalString(network.Code)
	data.CIDR = optionalString(network.CIDR)
	data.Gateway = optionalString(network.Gateway)
	data.Status = optionalString(network.Status)
	data.TypeID = int64ValueOrNull(network.Type.ID)
	data.CloudID = int64ValueOrNull(network.Zone.ID)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
