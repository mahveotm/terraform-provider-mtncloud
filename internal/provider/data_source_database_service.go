package provider

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type databaseSource struct{ dataSourceBase }

func NewDatabaseServiceDataSource() datasource.DataSource { return &databaseSource{} }
func (*databaseSource) Metadata(_ context.Context, r datasource.MetadataRequest, s *datasource.MetadataResponse) {
	s.TypeName = r.ProviderTypeName + "_database_service"
}
func databaseFields() catalogSchema {
	return catalogSchema{
		"instance_id":    catalogNumber("Member VM ID."),
		"tier":           catalogText("Application tier when available. Does not establish a primary."),
		"private_ip":     catalogText("Private member address in the requested network."),
		"plan_id":        catalogNumber("Current VM plan if reported."),
		"snapshot_count": catalogNumber("Complete or available VM snapshots. Null unless requested. Check freshness and database consistency separately."),
	}
}
func (*databaseSource) Schema(_ context.Context, _ datasource.SchemaRequest, s *datasource.SchemaResponse) {
	fields := catalogSchema{
		"product":             schema.StringAttribute{Required: true, Description: "mysql, postgres, mariadb, mongodb, boost_cache or managed_database."},
		"name":                schema.StringAttribute{Required: true, Description: "Expected standalone VM or managed application name."},
		"include_snapshots":   schema.BoolAttribute{Optional: true, Description: "Require snapshot inventory access for every running member."},
		"app_id":              catalogNumber("Linked managed application ID when known."),
		"provisioning_status": catalogText("Infrastructure status. Only running services expose nodes."),
		"nodes":               catalogList(databaseFields(), "Verified member inventory. Addresses are neither cluster VIPs nor proof of authenticated database readiness."),
	}
	for key, desc := range map[string]string{"order_id": "Catalog receipt ID.", "execution_id": "Original workflow execution ID.", "network_id": "Expected private network ID."} {
		fields[key] = schema.Int64Attribute{Required: true, Description: desc, Validators: []validator.Int64{int64validator.AtLeast(1)}}
	}
	fields["expected_app_id"] = schema.Int64Attribute{Optional: true, Description: "Pin the original managed application ID.", Validators: []validator.Int64{int64validator.AtLeast(1)}}
	fields["expected_instance_ids"] = schema.SetAttribute{Optional: true, ElementType: types.Int64Type, Description: "Pin the original member IDs. Changed membership reports drifted and suppresses all addresses."}
	fields["node_count"] = schema.Int64Attribute{Optional: true, Description: "Required for managed_database. Expected total number of VM members.", Validators: []validator.Int64{int64validator.AtLeast(1)}}
	s.Schema = schema.Schema{Attributes: fields, Description: "Discover private database members and optional recovery inventory by original order and execution. No database login is performed."}
}
func (d *databaseSource) Read(ctx context.Context, r datasource.ReadRequest, s *datasource.ReadResponse) {
	var product, name types.String
	var snap types.Bool
	var w client.CatalogAppExpectation
	get := func(k string, v any) { s.Diagnostics.Append(r.Config.GetAttribute(ctx, path.Root(k), v)...) }
	get("product", &product)
	get("name", &name)
	var baseline types.Set
	get("expected_instance_ids", &baseline)
	if !baseline.IsNull() {
		s.Diagnostics.Append(baseline.ElementsAs(ctx, &w.ExpectedIDs, false)...)
	}
	get("include_snapshots", &snap)
	for k, p := range map[string]*int64{"expected_app_id": &w.ID, "order_id": &w.OrderID, "execution_id": &w.ExecutionID, "network_id": &w.NetworkID, "node_count": &w.Nodes} {
		var x types.Int64
		get(k, &x)
		*p = x.ValueInt64()
	}
	if s.Diagnostics.HasError() {
		return
	}
	w.Name = name.ValueString()
	w.Code = map[string]string{"mysql": string(client.MySQL), "postgres": string(client.PostgreSQL), "mariadb": string(client.MariaDB), "mongodb": client.MongoCode, "boost_cache": client.BoostCacheCode, "managed_database": client.ManagedDBCode}[product.ValueString()]
	if w.ID > 0 && w.Code != client.ManagedDBCode || !baseline.IsNull() && int64(len(w.ExpectedIDs)) != max(1, w.Nodes) {
		s.Diagnostics.AddError("Invalid database baseline", "Supply one instance ID per expected node. Only managed databases have an application ID.")
		return
	}
	for _, id := range w.ExpectedIDs {
		if id <= 0 {
			s.Diagnostics.AddError("Invalid database baseline", "Instance IDs must be positive.")
			return
		}
	}
	if w.Code == "" || strings.TrimSpace(w.Name) == "" || (w.Code == client.ManagedDBCode) != (w.Nodes > 0) {
		s.Diagnostics.AddError("Invalid database selection", "Provide a supported product, a nonempty name and node_count only for managed_database.")
		return
	}
	v, err := d.client.DatabaseService(ctx, w, snap.ValueBool())
	if err != nil {
		opError(&s.Diagnostics, "Read", "Database service", err)
		return
	}
	s.State.Raw = r.Config.Raw
	set := func(k string, x any) { s.Diagnostics.Append(s.State.SetAttribute(ctx, path.Root(k), x)...) }
	positive := func(x int64) types.Int64 {
		if x > 0 {
			return types.Int64Value(x)
		}
		return types.Int64Null()
	}
	set("provisioning_status", v.Status)
	set("app_id", positive(v.AppID))
	var rows []catalogRow
	for _, n := range v.Nodes {
		count := types.Int64Null()
		if snap.ValueBool() {
			count = types.Int64Value(n.RecoveryPoints)
		}
		rows = append(rows, catalogRow{"instance_id": types.Int64Value(n.ID), "plan_id": positive(n.Plan), "tier": optionalString(n.Tier), "private_ip": types.StringValue(n.Address), "snapshot_count": count})
	}
	setCatalogList(ctx, s, "nodes", databaseFields(), rows)
}
