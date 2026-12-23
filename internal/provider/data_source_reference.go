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
	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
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
func (d *referenceSource) projectFilter() bool {
	return d.kind == "security_groups" || d.kind == "network_subnets"
}
func (d *referenceSource) fields() map[string]schema.Attribute {
	fields := map[string]schema.Attribute{
		"id":   schema.StringAttribute{Computed: true, Description: "MTN identifier."},
		"name": schema.StringAttribute{Computed: true, Description: "Display name."},
	}
	switch d.kind {
	case "storage_volume", "storage_volumes":
		fields["size_bytes"] = schema.Int64Attribute{Computed: true, Description: "Reported size in bytes."}
		fields["type_code"] = schema.StringAttribute{Computed: true, Description: "Volume type code."}
		fields["root_volume"] = schema.BoolAttribute{Computed: true, Description: "Whether this is a boot disk."}
		fields["resizeable"] = schema.BoolAttribute{Computed: true, Description: "Reported resize capability."}
		fields["encrypted"] = schema.BoolAttribute{Computed: true, Description: "Reported encryption state."}
	case "groups":
		fields["cloud_ids"] = schema.ListAttribute{Computed: true, ElementType: types.Int64Type, Description: "Associated cloud IDs, sorted numerically."}
	case "security_groups":
		fields["external_id"] = schema.StringAttribute{Computed: true, Description: "Cloud UUID when exactly one location matches."}
		fields["status"] = schema.StringAttribute{Computed: true, Description: "Status when exactly one location matches."}
	case "network_subnet", "network_subnets":
		if d.kind == "network_subnets" {
			fields["network_id"] = schema.Int64Attribute{Computed: true, Description: "Parent network ID."}
			fields["active"] = schema.BoolAttribute{Computed: true, Description: "Whether the subnet is active."}
			fields["dhcp_server"] = schema.BoolAttribute{Computed: true, Description: "Whether DHCP is enabled."}
		}
		fields["cidr"] = schema.StringAttribute{Computed: true, Description: "Subnet CIDR."}
	case "users":
		fields["name"] = schema.StringAttribute{Computed: true, Description: "Username."}
	case "floating_ips":
		fields["id"] = schema.StringAttribute{Computed: true, Description: "ID of the instance reporting this address."}
		fields["name"] = schema.StringAttribute{Computed: true, Description: "Instance name."}
		fields["address"] = schema.StringAttribute{Computed: true, Description: "External IP address reported by the instance."}
	case "load_balancer", "load_balancers":
		fields["address"] = schema.StringAttribute{Computed: true, Description: "Virtual IP address of the load balancer."}
	}
	switch d.kind {
	case "kubernetes_clusters", "instance_snapshots", "backups", "backup_results", "backup_restores", "virtual_images", "network_subnet", "network_subnets", "load_balancer", "load_balancers", "datastores", "storage_volume", "storage_volumes":
		fields["status"] = schema.StringAttribute{Computed: true, Description: "Reported status when available."}
	}
	return fields
}
func (d *referenceSource) Schema(_ context.Context, _ datasource.SchemaRequest, out *datasource.SchemaResponse) {
	a := map[string]schema.Attribute{"exact_name": schema.StringAttribute{Optional: true, Description: "Exact case-sensitive name filter."}}
	label := strings.ReplaceAll(d.kind, "_", " ")
	label = strings.ReplaceAll(label, "kubernetes", "Kubernetes")
	label = strings.ReplaceAll(label, "ssl ", "SSL ")
	desc := "Lists visible " + label + " by identifier. Only explicit filters apply."
	if d.kind == "floating_ips" {
		desc = "Lists external addresses reported on visible VM instances. Unassigned addresses and load balancer VIPs are excluded."
	}
	if d.single() {
		desc = "Finds one matching " + label + ". Set exactly one of `exact_name` or `lookup_id`."
		a["lookup_id"] = schema.StringAttribute{Optional: true, Description: "Exact MTN identifier. Conflicts with exact_name."}
		for k, v := range d.fields() {
			a[k] = v
		}
	} else {
		a[d.kind] = schema.ListNestedAttribute{Computed: true, Description: "Matching entries sorted by ID.", NestedObject: schema.NestedAttributeObject{Attributes: d.fields()}}
	}
	if d.kind == "instance_snapshots" {
		a["instance_id"] = schema.Int64Attribute{Required: true, Description: "Source instance ID."}
	}
	if strings.HasPrefix(d.kind, "load_balancer") {
		a["network_id"] = schema.Int64Attribute{Required: true, Description: "Private network ID for MTN load balancer discovery."}
	}
	if strings.HasPrefix(d.kind, "network_subnet") {
		a["network_id"] = schema.Int64Attribute{Optional: true, Description: "Only return subnets of this network."}
	}
	if d.projectFilter() {
		a["resource_pool_id"] = schema.Int64Attribute{Optional: true, Description: "Only return entries with a verified location in this numeric project ID."}
		a["resource_pool"] = schema.StringAttribute{Optional: true, Description: "Project name or code resolved within the provider group and cloud."}
		a["use_provider_project"] = schema.BoolAttribute{Optional: true, Description: "Use the provider group and project defaults. Choose at most one project filter. Without a filter the inventory remains tenant-wide."}
	}
	out.Schema = schema.Schema{Attributes: a, Description: desc}
}

func (d *referenceSource) Read(ctx context.Context, r datasource.ReadRequest, out *datasource.ReadResponse) {
	var name, id types.String
	var network, pool, instance types.Int64
	get := func(k string, v any) { out.Diagnostics.Append(r.Config.GetAttribute(ctx, path.Root(k), v)...) }
	get("exact_name", &name)
	if d.kind == "instance_snapshots" {
		get("instance_id", &instance)
	}
	if d.single() {
		get("lookup_id", &id)
		if (name.ValueString() == "") == (id.ValueString() == "") {
			out.Diagnostics.AddError("Invalid selector", "Specify exactly one nonempty exact_name or lookup_id.")
			return
		}
	}
	if strings.HasPrefix(d.kind, "load_balancer") || strings.HasPrefix(d.kind, "network_subnet") {
		get("network_id", &network)
	}
	var project types.String
	var defaults types.Bool
	if d.projectFilter() {
		get("resource_pool_id", &pool)
		get("resource_pool", &project)
		get("use_provider_project", &defaults)
	}
	if out.Diagnostics.HasError() {
		return
	}
	if (!pool.IsNull() && pool.ValueInt64() <= 0) || (!network.IsNull() && network.ValueInt64() <= 0) || (!name.IsNull() && name.ValueString() == "") || (!id.IsNull() && id.ValueString() == "") {
		out.Diagnostics.AddError("Invalid filter", "Use positive IDs for scope filters. Omit unused selectors instead of setting them to an empty string.")
		return
	}
	kind := d.kind
	if d.single() {
		kind += "s"
	}
	scope := client.ReferenceScope{InstanceID: instance.ValueInt64(), NetworkID: network.ValueInt64(), PoolID: pool.ValueInt64()}
	if !project.IsNull() || defaults.ValueBool() {
		if !pool.IsNull() || (!project.IsNull() && defaults.ValueBool()) {
			out.Diagnostics.AddError("Conflicting project filters", "Select only one of resource_pool, resource_pool_id or use_provider_project.")
			return
		}
		selected := project.ValueString()
		if defaults.ValueBool() {
			selected = d.defaults.ResourcePool
		}
		if selected == "" || d.defaults.Group == "" {
			out.Diagnostics.AddError("Missing project scope", "Set the provider group and a nonempty project name or code.")
			return
		}
		group, err := d.discoveryGroup(ctx, d.defaults.Group)
		if err != nil {
			out.Diagnostics.AddError("Resolve group", err.Error())
			return
		}
		resolved, err := d.discoveryPool(ctx, group, selected)
		if err != nil {
			out.Diagnostics.AddError("Resolve project", err.Error())
			return
		}
		scope.CloudID, scope.PoolID = group.CloudIDs[0], resolved.ID
	}
	rows, err := d.client.References(ctx, kind, scope)
	if err != nil {
		out.Diagnostics.AddError("Read "+kind+" failed", "MTN did not return a complete, verifiable inventory. Check permissions, scope and API availability.")
		return
	}
	fields := d.fields()
	objTypes := map[string]attr.Type{}
	for k := range fields {
		objTypes[k] = fields[k].GetType()
	}
	var entries []attr.Value
	for _, v := range rows {
		if !name.IsNull() && name.ValueString() != v.Name || !id.IsNull() && id.ValueString() != v.ID {
			continue
		}
		data := map[string]attr.Value{"id": types.StringValue(v.ID), "name": types.StringValue(v.Name)}
		switch d.kind {
		case "storage_volume", "storage_volumes":
			data["size_bytes"] = int64ValueOrNull(v.MaxStorage)
			data["type_code"] = optionalString(v.VolumeType)
			data["root_volume"] = maybeBool(v.RootVolume)
			data["resizeable"] = maybeBool(v.Resizeable)
			data["encrypted"] = maybeBool(v.IsEncrypted)
		case "groups":
			slices.Sort(v.CloudIDs)
			ids, diags := types.ListValueFrom(ctx, types.Int64Type, append([]int64{}, v.CloudIDs...))
			out.Diagnostics.Append(diags...)
			data["cloud_ids"] = ids
		case "security_groups":
			data["external_id"] = optionalString(v.ExternalID)
		case "network_subnets":
			data["network_id"] = int64ValueOrNull(v.NetworkID)
			data["active"] = maybeBool(v.Active)
			data["dhcp_server"] = maybeBool(v.DHCPServer)
		}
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
