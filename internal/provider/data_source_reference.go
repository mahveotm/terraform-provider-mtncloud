package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type referenceSource struct {
	dataSourceBase
	kind string
}

func reference(kind string) func() datasource.DataSource {
	return func() datasource.DataSource { return &referenceSource{kind: kind} }
}
func (d *referenceSource) Metadata(_ context.Context, r datasource.MetadataRequest, out *datasource.MetadataResponse) {
	out.TypeName = r.ProviderTypeName + "_" + d.kind
}
func (d *referenceSource) single() bool { return !strings.HasSuffix(d.kind, "s") }
func (d *referenceSource) fields() map[string]schema.Attribute {
	fields := map[string]schema.Attribute{
		"id":   schema.StringAttribute{Computed: true, Description: "MTN identifier. For floating addresses this identifies the instance."},
		"name": schema.StringAttribute{Computed: true, Description: "Display name, username for users, or instance name for addresses."},
	}
	switch d.kind {
	case "network_subnet", "network_subnets":
		fields["cidr"] = schema.StringAttribute{Computed: true, Description: "Subnet CIDR."}
	case "floating_ips", "load_balancer", "load_balancers":
		fields["address"] = schema.StringAttribute{Computed: true, Description: "Reported external IP or load balancer VIP."}
	}
	switch d.kind {
	case "virtual_images", "network_subnet", "network_subnets", "load_balancer", "load_balancers", "datastores", "storage_volumes":
		fields["status"] = schema.StringAttribute{Computed: true, Description: "Reported status when available."}
	}
	return fields
}
func (d *referenceSource) Schema(_ context.Context, _ datasource.SchemaRequest, out *datasource.SchemaResponse) {
	a := map[string]schema.Attribute{"exact_name": schema.StringAttribute{Optional: true, Description: "Exact case-sensitive name filter."}}
	desc := "Lists visible " + strings.ReplaceAll(d.kind, "_", " ") + " by identifier. Only explicit filters apply."
	if d.kind == "floating_ips" {
		desc = "Lists external addresses reported on visible VM instances. Unassigned addresses and load balancer VIPs are excluded."
	}
	if d.single() {
		desc = "Finds a unique " + strings.ReplaceAll(d.kind, "_", " ") + " by exact_name or lookup_id."
		a["lookup_id"] = schema.StringAttribute{Optional: true, Description: "Exact MTN identifier. Conflicts with exact_name."}
		for k, v := range d.fields() {
			a[k] = v
		}
	} else {
		a[d.kind] = schema.ListNestedAttribute{Computed: true, Description: "Matching entries sorted by ID.", NestedObject: schema.NestedAttributeObject{Attributes: d.fields()}}
	}
	if strings.HasPrefix(d.kind, "load_balancer") {
		a["network_id"] = schema.Int64Attribute{Required: true, Description: "Private network ID for MTN load balancer discovery."}
	}
	if strings.HasPrefix(d.kind, "network_subnet") {
		a["network_id"] = schema.Int64Attribute{Optional: true, Description: "Only return subnets of this network."}
	}
	if d.kind == "security_groups" {
		a["resource_pool_id"] = schema.Int64Attribute{Optional: true, Description: "Include only groups with a confirmed location in this project."}
	}
	out.Schema = schema.Schema{Attributes: a, Description: desc}
}

func (d *referenceSource) Read(ctx context.Context, r datasource.ReadRequest, out *datasource.ReadResponse) {
	var name, id types.String
	var network, pool types.Int64
	get := func(k string, v any) { out.Diagnostics.Append(r.Config.GetAttribute(ctx, path.Root(k), v)...) }
	get("exact_name", &name)
	if d.single() {
		get("lookup_id", &id)
		if (name.ValueString() == "") == (id.ValueString() == "") {
			out.Diagnostics.AddError("Invalid selector", "Provide exactly one non-empty selector.")
			return
		}
	}
	if strings.HasPrefix(d.kind, "load_balancer") || strings.HasPrefix(d.kind, "network_subnet") {
		get("network_id", &network)
	}
	if d.kind == "security_groups" {
		get("resource_pool_id", &pool)
	}
	if out.Diagnostics.HasError() {
		return
	}
	if (!pool.IsNull() && pool.ValueInt64() <= 0) || (!network.IsNull() && network.ValueInt64() <= 0) || (!name.IsNull() && name.ValueString() == "") || (!id.IsNull() && id.ValueString() == "") {
		out.Diagnostics.AddError("Invalid filter", "Use positive scope IDs and nonempty selectors.")
		return
	}
	kind := d.kind
	if d.single() {
		kind += "s"
	}
	rows, err := d.client.References(ctx, kind, network.ValueInt64(), pool.ValueInt64())
	if err != nil {
		out.Diagnostics.AddError("Read "+kind+" failed", "MTN did not return a complete, verifiable inventory. Check permissions, scope and API availability.")
		return
	}
	fields := d.fields()
	objTypes := map[string]attr.Type{}
	for k := range fields {
		objTypes[k] = types.StringType
	}
	var entries []attr.Value
	for _, v := range rows {
		if !name.IsNull() && name.ValueString() != v.Name || !id.IsNull() && id.ValueString() != v.ID {
			continue
		}
		data := map[string]attr.Value{"id": types.StringValue(v.ID), "name": types.StringValue(v.Name)}
		for k, s := range map[string]string{"status": v.Status, "cidr": v.CIDR, "address": v.Address} {
			if fields[k] != nil {
				data[k] = optionalString(s)
			}
		}
		obj, diags := types.ObjectValue(objTypes, data)
		out.Diagnostics.Append(diags...)
		entries = append(entries, obj)
	}
	out.State.Raw = r.Config.Raw
	if d.single() {
		if len(entries) != 1 {
			out.Diagnostics.AddError("Non-unique inventory result", fmt.Sprintf("Expected one entry, found %d. Check scope and identifier.", len(entries)))
			return
		}
		for k, v := range entries[0].(types.Object).Attributes() {
			out.Diagnostics.Append(out.State.SetAttribute(ctx, path.Root(k), v)...)
		}
		return
	}
	slices.SortFunc(entries, func(a, b attr.Value) int {
		return strings.Compare(a.(types.Object).Attributes()["id"].(types.String).ValueString(), b.(types.Object).Attributes()["id"].(types.String).ValueString())
	})
	list, diags := types.ListValue(types.ObjectType{AttrTypes: objTypes}, entries)
	out.Diagnostics.Append(diags...)
	out.Diagnostics.Append(out.State.SetAttribute(ctx, path.Root(kind), list)...)
}
