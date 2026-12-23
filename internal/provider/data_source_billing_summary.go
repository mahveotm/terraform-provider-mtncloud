package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type billingSummaryDataSource struct{ dataSourceBase }

func NewBillingSummaryDataSource() datasource.DataSource { return &billingSummaryDataSource{} }

func (d *billingSummaryDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_billing_summary"
}

func (d *billingSummaryDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := invoiceFields()
	attrs["period"] = invoicePeriodAttribute(true)
	resp.Schema = schema.Schema{
		Description: "Reads the authenticated tenant's consolidated monthly invoice. The read fails when the account summary is missing or ambiguous. Charges may be estimates and can lag usage. Check the currency, estimate flag and timestamps before relying on the reported amount. This data source cannot determine wallet credit or remaining spending allowance. Protect Terraform state because it contains financial information.",
		Attributes:  attrs,
	}
}

func (d *billingSummaryDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var period types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("period"), &period)...)
	if resp.Diagnostics.HasError() {
		return
	}
	invoice, err := d.client.BillingSummary(ctx, period.ValueString())
	if err != nil {
		opError(&resp.Diagnostics, "Read", "Billing Summary", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, invoiceRow(invoice))...)
}
