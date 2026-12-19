package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type mosAccess struct{ dataSourceBase }

func NewMOSAccessDataSource() datasource.DataSource { return &mosAccess{} }

func (*mosAccess) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mos_access"
}

const mosSetup = "Set MTN_MOS_ENDPOINT to a trusted HTTPS origin. Use one tenant MOS key pair with matching endpoint metadata in Cypher or set both MTN_MOS_ACCESS_KEY and MTN_MOS_SECRET_KEY in the runner environment. Credentials are never stored in Terraform state."

func (*mosAccess) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Verifies signed MOS owner discovery without ordering or rotating tenant keys. " + mosSetup, Attributes: map[string]schema.Attribute{
		"id":         schema.StringAttribute{Computed: true, Description: "Identifier for this configuration."},
		"configured": schema.BoolAttribute{Computed: true, Description: "A signed bucket listing returned a storage owner. This does not test bucket permissions."},
		"endpoint":   schema.StringAttribute{Computed: true, Description: "Configured HTTPS origin, when available."},
		"source":     schema.StringAttribute{Computed: true, Description: "Credential source, either environment or cypher, when available."},
	}}
}

func (d *mosAccess) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	m, err := d.client.MOS(ctx)
	if err != nil {
		opError(&resp.Diagnostics, "Discover", "MOS access", err)
		return
	}
	data := struct {
		ID         types.String `tfsdk:"id"`
		Configured types.Bool   `tfsdk:"configured"`
		Endpoint   types.String `tfsdk:"endpoint"`
		Source     types.String `tfsdk:"source"`
	}{types.StringValue("mos"), types.BoolValue(m != nil), types.StringNull(), types.StringNull()}
	if m != nil {
		data.Endpoint = types.StringValue(m.Endpoint)
		data.Source = types.StringValue(m.Source)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
