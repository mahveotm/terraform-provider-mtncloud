package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type resourceCostsDataSource struct{ dataSourceBase }

func NewResourceCostsDataSource() datasource.DataSource { return &resourceCostsDataSource{} }

func (*resourceCostsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_resource_costs"
}

func (*resourceCostsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	id := func(description string) schema.Int64Attribute {
		return schema.Int64Attribute{Optional: true, Description: description, Validators: []validator.Int64{int64validator.AtLeast(1)}}
	}
	resp.Schema = schema.Schema{
		Description: "Lists resource invoices for one billing period and one resource view. Instance summaries and ComputeServer charges can overlap. Never add these views together or combine currencies. For tenant spending use mtncloud_billing_summary. An empty result does not prove zero spend.",
		Attributes: map[string]schema.Attribute{
			"period": invoicePeriodAttribute(true),
			"ref_type": schema.StringAttribute{
				Required: true, Description: "Select Instance for instance summaries or ComputeServer for individual server invoices.",
				Validators: []validator.String{stringvalidator.OneOf("Instance", "ComputeServer")},
			},
			"resource_id":        id("Optional ref_id in the selected view. Server IDs may differ from instance IDs."),
			"project_id":         id("Only include invoices explicitly attributed to this project by MTN. No project is inferred from current inventory."),
			"unattributed_count": catalogNumber("Number of matching invoices missing a project ID before project filtering. A positive count means a project review may be incomplete."),
			"costs":              catalogList(invoiceFields(), "Matching invoices in invoice ID order. Check estimate, currency and the reference ID on each row."),
		},
	}
}

func (d *resourceCostsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var period, refType string
	var resourceID, projectID types.Int64
	get := func(name string, value any) {
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(name), value)...)
	}
	get("period", &period)
	get("ref_type", &refType)
	get("resource_id", &resourceID)
	get("project_id", &projectID)
	if resp.Diagnostics.HasError() {
		return
	}
	invoices, err := d.client.ListInvoices(ctx)
	if err != nil {
		opError(&resp.Diagnostics, "Read", "Resource Costs", err)
		return
	}
	rows, missing, err := resourceCosts(invoices, period, refType, resourceID.ValueInt64(), projectID.ValueInt64())
	if err != nil {
		opError(&resp.Diagnostics, "Read", "Resource Costs", err)
		return
	}
	resp.State.Raw = req.Config.Raw
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("costs"), rows)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("unattributed_count"), missing)...)
}

func resourceCosts(invoices []client.Invoice, period, refType string, resourceID, projectID int64) ([]invoiceState, int64, error) {
	rows := make([]invoiceState, 0)
	var missing int64
	for _, v := range invoices {
		if v.Period != period || v.RefType != refType || (resourceID != 0 && v.RefID != resourceID) {
			continue
		}
		if v.SummaryInvoice != (refType == "Instance") {
			return nil, 0, fmt.Errorf("invoice %d has an unexpected summary flag for this resource view", v.ID)
		}
		if v.ProjectID == 0 {
			missing++
		}
		if projectID == 0 || projectID == v.ProjectID {
			rows = append(rows, invoiceRow(v))
		}
	}
	return rows, missing, nil
}
