package provider

import (
	"context"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type invoicesDataSource struct{ dataSourceBase }

func NewInvoicesDataSource() datasource.DataSource { return &invoicesDataSource{} }

func (d *invoicesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_invoices"
}

func invoicePeriodAttribute(required bool) schema.StringAttribute {
	return schema.StringAttribute{Required: required, Optional: !required, Description: "Calendar month in YYYYMM format.",
		Validators: []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(client.InvoicePeriodPattern), "must be a calendar month in YYYYMM format")}}
}

func invoiceFields() map[string]schema.Attribute {
	text := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{Computed: true, Description: desc}
	}
	return map[string]schema.Attribute{
		"id":              schema.Int64Attribute{Computed: true, Description: "Invoice ID."},
		"account_id":      schema.Int64Attribute{Computed: true, Description: "Authenticated tenant ID."},
		"period":          text("Invoice month in YYYYMM format."),
		"interval":        text("Billing interval reported by MTN."),
		"ref_type":        text("MTN reference type, such as Account, Instance or ComputeServer."),
		"ref_id":          schema.Int64Attribute{Computed: true, Description: "ID in the reference type's namespace."},
		"project_id":      schema.Int64Attribute{Computed: true, Description: "Project ID when reported, otherwise null."},
		"currency":        text("Three-letter currency code."),
		"total_price":     text("The API’s `totalPrice` as an exact decimal string in the invoice currency. The monthly spending limit checks this field on the account summary."),
		"running_price":   text("The API’s `runningPrice` as an exact decimal string, or null when absent. This amount can lag usage and differ from `total_price`. Do not add the two amounts."),
		"estimate":        schema.BoolAttribute{Computed: true, Description: "True when MTN marks the amount as estimated."},
		"summary_invoice": schema.BoolAttribute{Computed: true, Description: "MTN summary flag. Multiple levels can report true."},
		"last_updated":    text("RFC 3339 update timestamp."),
		"last_cost_date":  text("RFC 3339 cost timestamp when available, otherwise null."),
	}
}

type invoiceState struct {
	ID             int64        `tfsdk:"id"`
	AccountID      int64        `tfsdk:"account_id"`
	Period         string       `tfsdk:"period"`
	Interval       string       `tfsdk:"interval"`
	RefType        string       `tfsdk:"ref_type"`
	RefID          int64        `tfsdk:"ref_id"`
	ProjectID      types.Int64  `tfsdk:"project_id"`
	Currency       string       `tfsdk:"currency"`
	TotalPrice     string       `tfsdk:"total_price"`
	RunningPrice   types.String `tfsdk:"running_price"`
	Estimate       bool         `tfsdk:"estimate"`
	SummaryInvoice bool         `tfsdk:"summary_invoice"`
	LastUpdated    string       `tfsdk:"last_updated"`
	LastCostDate   types.String `tfsdk:"last_cost_date"`
}

func invoiceRow(v client.Invoice) invoiceState {
	return invoiceState{ID: v.ID, AccountID: v.AccountID, Period: v.Period, Interval: v.Interval, RefType: v.RefType, RefID: v.RefID,
		ProjectID: int64ValueOrNull(v.ProjectID), Currency: v.Currency, TotalPrice: v.TotalPrice, RunningPrice: optionalString(v.RunningPrice),
		Estimate: v.Estimate, SummaryInvoice: v.SummaryInvoice,
		LastUpdated: v.LastUpdated, LastCostDate: optionalString(v.LastCostDate)}
}

func (d *invoicesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Lists monthly invoices visible to the authenticated tenant over verified HTTPS. The provider reads the complete inventory before applying filters. Account, group, instance and server invoices overlap. Do not add prices across levels. Amounts do not represent wallet credit or available funds.",
		Attributes: map[string]schema.Attribute{
			"period":          invoicePeriodAttribute(false),
			"ref_type":        schema.StringAttribute{Optional: true, Description: "Exact case-sensitive MTN reference type, for example Account.", Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
			"summary_invoice": schema.BoolAttribute{Optional: true, Description: "Filter by the summary flag. Use `ref_type = \"Account\"` to select tenant-level invoices."},
			"invoices":        schema.ListNestedAttribute{Computed: true, Description: "Matching invoices ordered by ascending ID.", NestedObject: schema.NestedAttributeObject{Attributes: invoiceFields()}},
		}}
}

func (d *invoicesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var period, refType types.String
	var summary types.Bool
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("period"), &period)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("ref_type"), &refType)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("summary_invoice"), &summary)...)
	if resp.Diagnostics.HasError() {
		return
	}
	invoices, err := d.client.ListInvoices(ctx)
	if err != nil {
		opError(&resp.Diagnostics, "Read", "Invoices", err)
		return
	}
	rows := make([]invoiceState, 0, len(invoices))
	for _, v := range invoices {
		if !period.IsNull() && period.ValueString() != v.Period || !refType.IsNull() && refType.ValueString() != v.RefType || !summary.IsNull() && summary.ValueBool() != v.SummaryInvoice {
			continue
		}
		rows = append(rows, invoiceRow(v))
	}
	resp.State.Raw = req.Config.Raw
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("invoices"), rows)...)
}
