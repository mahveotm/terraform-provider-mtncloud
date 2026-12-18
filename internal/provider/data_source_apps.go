package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type appsSource struct{ dataSourceBase }
type appSource struct{ dataSourceBase }

func NewAppsDataSource() datasource.DataSource { return &appsSource{} }
func NewAppDataSource() datasource.DataSource  { return &appSource{} }

func (*appsSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_apps"
}
func (*appSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_app"
}

func appFields() catalogSchema {
	return catalogSchema{"id": catalogNumber("Application ID."), "name": catalogText("Application name."), "status": catalogText("Raw MTN application status.")}
}
func (*appsSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Lists visible MTN applications by ID. A name may match multiple applications and does not establish ownership.", Attributes: catalogSchema{
		"name_regex": catalogInput("Regular expression applied to application names."),
		"apps":       catalogList(appFields(), "Matching applications in ID order."),
	}}
}
func (d *appsSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	re := catalogFilter(ctx, req, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	apps, err := d.client.ListApps(ctx)
	if err != nil {
		opError(&resp.Diagnostics, "List", "Applications", err)
		return
	}
	var rows []catalogRow
	for _, a := range apps {
		if re.MatchString(a.Name) {
			rows = append(rows, catalogRow{"id": types.Int64Value(a.ID), "name": optionalString(a.Name), "status": optionalString(a.Status)})
		}
	}
	resp.State.Raw = req.Config.Raw
	setCatalogList(ctx, resp, "apps", appFields(), rows)
}

func appMemberFields() catalogSchema {
	return catalogSchema{"instance_id": catalogNumber("Member VM ID."), "tier": catalogText("Application tier when reported."), "status": catalogText("VM status, null when the VM is not visible."), "network_id": catalogNumber("Primary network ID when known.")}
}

func (*appSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	fields := appFields()
	positive := []validator.Int64{int64validator.AtLeast(1)}
	fields["id"] = schema.Int64Attribute{Optional: true, Computed: true, Validators: positive, Description: "Application ID. Supply this or order_id. When both are set the workflow must link to this ID."}
	fields["order_id"] = schema.Int64Attribute{Optional: true, Validators: positive, Description: "Catalog inventory receipt. Requires a completed workflow with an explicit application link."}
	fields["execution_id"] = schema.Int64Attribute{Optional: true, Computed: true, Validators: positive, Description: "Pin the original execution when using order_id. Otherwise reports the linked execution if available."}
	fields["network_id"] = schema.Int64Attribute{Optional: true, Validators: positive, Description: "Expected primary network of every VM. The provider also checks each VM against its network's cloud and project."}
	fields["expected_instance_ids"] = schema.SetAttribute{Optional: true, ElementType: types.Int64Type, Description: "Original member IDs from an independently verified snapshot. Omit to skip drift comparison."}
	fields["added_instance_ids"] = schema.SetAttribute{Computed: true, ElementType: types.Int64Type, Description: "Unexpected VM IDs, null without a baseline."}
	fields["missing_instance_ids"] = schema.SetAttribute{Computed: true, ElementType: types.Int64Type, Description: "Expected VM IDs absent from membership, null without a baseline."}
	fields["members"] = catalogList(appMemberFields(), "Current members by VM ID, including partially visible instances.")
	fields["provisioning_status"] = catalogText("Infrastructure assessment in priority order: failed, drifted, unverified, pending or running. Running does not verify service connectivity or ownership.")
	resp.Schema = schema.Schema{Description: "Reads an MTN application and checks its members. A catalog link identifies the application only. This read grants no deletion rights.", Attributes: fields}
}
func (d *appSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	diags := &resp.Diagnostics
	var ref client.AppReference
	for key, dest := range map[string]*int64{"id": &ref.ID, "order_id": &ref.OrderID, "execution_id": &ref.ExecutionID, "network_id": &ref.NetworkID} {
		var v types.Int64
		diags.Append(req.Config.GetAttribute(ctx, path.Root(key), &v)...)
		*dest = v.ValueInt64()
	}
	var baseline types.Set
	diags.Append(req.Config.GetAttribute(ctx, path.Root("expected_instance_ids"), &baseline)...)
	if !baseline.IsNull() {
		ref.ExpectedIDs = []int64{}
		diags.Append(baseline.ElementsAs(ctx, &ref.ExpectedIDs, false)...)
	}
	if diags.HasError() {
		return
	}
	app, err := d.client.ObserveApp(ctx, ref)
	if err != nil {
		opError(diags, "Read", "Application", err)
		return
	}
	resp.State.Raw = req.Config.Raw
	set := func(k string, v any) { diags.Append(resp.State.SetAttribute(ctx, path.Root(k), v)...) }
	set("id", app.ID)
	set("name", optionalString(app.Name))
	set("status", optionalString(app.Status))
	if app.ExecutionID > 0 {
		set("execution_id", app.ExecutionID)
	}
	set("provisioning_status", app.Delivery)
	if !baseline.IsNull() {
		set("added_instance_ids", append([]int64{}, app.Added...))
		set("missing_instance_ids", append([]int64{}, app.Missing...))
	}
	var rows []catalogRow
	for _, m := range app.Members {
		net := types.Int64Null()
		if m.NetworkID > 0 {
			net = types.Int64Value(m.NetworkID)
		}
		rows = append(rows, catalogRow{"instance_id": types.Int64Value(m.ID), "tier": optionalString(m.Tier), "status": optionalString(m.Status), "network_id": net})
	}
	setCatalogList(ctx, resp, "members", appMemberFields(), rows)
}
