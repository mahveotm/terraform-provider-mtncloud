package provider

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type discoverySource struct {
	dataSourceBase
	kind string
}

func NewProjectDataSource() datasource.DataSource   { return &discoverySource{kind: "project"} }
func NewProjectsDataSource() datasource.DataSource  { return &discoverySource{kind: "projects"} }
func NewPlansDataSource() datasource.DataSource     { return &discoverySource{kind: "plans"} }
func NewInstanceDataSource() datasource.DataSource  { return &discoverySource{kind: "instance"} }
func NewInstancesDataSource() datasource.DataSource { return &discoverySource{kind: "instances"} }
func NewNetworksDataSource() datasource.DataSource  { return &discoverySource{kind: "networks"} }
func NewRoutersDataSource() datasource.DataSource   { return &discoverySource{kind: "routers"} }

func (d *discoverySource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + d.kind
}

func (d *discoverySource) single() bool { return d.kind == "project" || d.kind == "instance" }
func (d *discoverySource) usesPool() bool {
	return d.kind == "plans" || d.kind == "instance" || d.kind == "instances" || d.kind == "networks" || d.kind == "routers"
}

func (d *discoverySource) fields() map[string]schema.Attribute {
	text := func(desc string) schema.Attribute { return schema.StringAttribute{Computed: true, Description: desc} }
	number := func(desc string) schema.Attribute { return schema.Int64Attribute{Computed: true, Description: desc} }
	fields := map[string]schema.Attribute{"id": number("Numeric identifier."), "name": text("Name in MTN Cloud.")}
	switch d.kind {
	case "project", "projects":
		fields["code"] = text("Resource pool code, for example pool-208.")
		fields["cloud_id"] = number("Cloud ID.")
		fields["group_id"] = number("Group ID.")
	case "plans":
		fields["code"] = text("Plan code.")
		fields["max_cpu"] = number("Virtual CPUs.")
		fields["max_memory"] = number("Memory in bytes.")
		fields["max_storage"] = number("Root disk size in bytes.")
	case "instance", "instances":
		fields["status"] = text("Instance status.")
		fields["type"] = text("Instance type code.")
		fields["plan"] = text("Service plan name.")
		fields["private_ip"] = text("Private IP address.")
		fields["public_ip"] = text("Public IP address.")
		fields["resource_pool_id"] = text("Resource pool code.")
		fields["group_id"] = number("Group ID.")
		fields["cloud_id"] = number("Cloud ID.")
		fields["network_ids"] = schema.ListAttribute{Computed: true, ElementType: types.Int64Type, Description: "Attached network IDs, primary first when known."}
	case "networks":
		fields["cidr"] = text("Network CIDR.")
		fields["gateway"] = text("Gateway address.")
		fields["status"] = text("Network status.")
		fields["cloud_id"] = number("Cloud ID.")
		fields["resource_pool_id"] = number("Numeric resource pool ID.")
	case "routers":
		fields["status"] = text("Router status.")
		fields["external_ip"] = text("Public IP address.")
		fields["external_network"] = text("External network name.")
		fields["network_ids"] = schema.ListAttribute{Computed: true, ElementType: types.Int64Type, Description: "Internal network IDs, excluding the external gateway."}
		fields["enabled"] = schema.BoolAttribute{Computed: true, Description: "Whether the router is enabled."}
	}
	return fields
}

func (d *discoverySource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := map[string]schema.Attribute{}
	desc := "Lists MTN Cloud " + d.kind + " sorted by name and ID."
	if d.single() {
		desc = "Looks up a single MTN Cloud " + d.kind + " by numeric ID or exact name. Specify exactly one of `id` or `name`."
		attrs = d.fields()
		attrs["id"] = schema.Int64Attribute{Optional: true, Computed: true, Description: "Positive numeric identifier. Returned when looking up by `name`."}
		attrs["name"] = schema.StringAttribute{Optional: true, Computed: true, Description: "Exact name. Returned when looking up by `id`."}
	} else {
		attrs["name_regex"] = schema.StringAttribute{Optional: true, Description: "Regular expression to match against names."}
		attrs[d.kind] = schema.ListNestedAttribute{Computed: true, Description: "Matching " + d.kind + ".", NestedObject: schema.NestedAttributeObject{Attributes: d.fields()}}
	}
	group := "Group name. Defaults to the provider group."
	if d.kind == "project" || d.kind == "projects" || d.kind == "plans" {
		group += " A group with an associated cloud is required here or on the provider."
	}
	if d.kind == "plans" {
		group += " If the group spans multiple clouds, select one with the provider's `cloud_id`."
	}
	attrs["group"] = schema.StringAttribute{Optional: true, Description: group}
	if d.usesPool() {
		attrs["resource_pool"] = schema.StringAttribute{Optional: true, Description: "Project name or pool code. Defaults to the provider project. Both forms require a group with one cloud after applying the provider’s `cloud_id` filter."}
	}
	if d.kind == "plans" {
		attrs["type"] = schema.StringAttribute{Required: true, Description: "Instance type code, for example `MTN-CS10`. The type must have a default layout."}
	}
	resp.Schema = schema.Schema{Attributes: attrs, Description: desc}
}

type inventoryRow struct {
	id     int64
	name   string
	values map[string]attr.Value
}

type inventoryFilter struct {
	group, pool, instanceType, name string
	id                              int64
}

func (d *discoverySource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	readString := func(key string) string {
		var value types.String
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(key), &value)...)
		return value.ValueString()
	}
	var f inventoryFilter
	var pattern *regexp.Regexp
	if d.single() {
		var id types.Int64
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("id"), &id)...)
		f.id = id.ValueInt64()
		f.name = readString("name")
		if (!id.IsNull() && f.id <= 0) || (f.id > 0) == (f.name != "") {
			resp.Diagnostics.AddError("Invalid lookup", "Specify exactly one positive id or non-empty name.")
			return
		}
	} else {
		var err error
		pattern, err = regexp.Compile(readString("name_regex"))
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("name_regex"), "Invalid name filter", err.Error())
			return
		}
	}
	f.group = firstNonEmpty(readString("group"), d.defaults.Group)
	if d.usesPool() {
		f.pool = firstNonEmpty(readString("resource_pool"), d.defaults.ResourcePool)
	}
	if d.kind == "plans" {
		f.instanceType = readString("type")
	}
	if resp.Diagnostics.HasError() {
		return
	}

	rows, err := d.inventory(ctx, f)
	if err != nil {
		resp.Diagnostics.AddError("Read MTN Cloud "+d.kind+" failed", err.Error())
		return
	}
	resp.State.Raw = req.Config.Raw
	if d.single() {
		var match *inventoryRow
		for i, row := range rows {
			if (f.id > 0 && f.id == row.id) || (f.name != "" && f.name == row.name) {
				if match != nil {
					resp.Diagnostics.AddError("Ambiguous "+d.kind, "Multiple matches found. Use a unique ID or narrow the scope.")
					return
				}
				match = &rows[i]
			}
		}
		if match == nil {
			resp.Diagnostics.AddError("No matching "+d.kind, "Check the identifier and configured scope.")
			return
		}
		match.values["id"] = types.Int64Value(match.id)
		match.values["name"] = types.StringValue(match.name)
		for key, value := range match.values {
			resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(key), value)...)
		}
		return
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].name == rows[j].name {
			return rows[i].id < rows[j].id
		}
		return rows[i].name < rows[j].name
	})
	fieldTypes := map[string]attr.Type{}
	for key, field := range d.fields() {
		fieldTypes[key] = field.GetType()
	}
	elements := make([]attr.Value, 0, len(rows))
	for _, row := range rows {
		if !pattern.MatchString(row.name) {
			continue
		}
		row.values["id"] = types.Int64Value(row.id)
		row.values["name"] = types.StringValue(row.name)
		obj, diags := types.ObjectValue(fieldTypes, row.values)
		resp.Diagnostics.Append(diags...)
		elements = append(elements, obj)
	}
	list, diags := types.ListValue(types.ObjectType{AttrTypes: fieldTypes}, elements)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(d.kind), list)...)
}

func (d *discoverySource) inventory(ctx context.Context, f inventoryFilter) ([]inventoryRow, error) {
	var rows []inventoryRow
	group, err := d.discoveryGroup(ctx, f.group)
	if err != nil {
		return nil, err
	}
	if d.kind == "project" || d.kind == "projects" || d.kind == "plans" {
		if group == nil || len(group.CloudIDs) == 0 {
			return nil, fmt.Errorf("set group on the provider or data source to a group with a cloud")
		}
		if d.kind != "plans" {
			for _, cloud := range group.CloudIDs {
				pools, err := d.client.ListResourcePools(ctx, cloud, group.ID)
				if err != nil {
					return nil, err
				}
				for _, p := range pools {
					rows = append(rows, inventoryRow{p.ID, p.Name, map[string]attr.Value{"code": types.StringValue(p.ProvisioningCode()), "cloud_id": types.Int64Value(cloud), "group_id": types.Int64Value(group.ID)}})
				}
			}
			return rows, nil
		}
	}
	var poolCode string
	if f.pool != "" {
		pool, err := d.discoveryPool(ctx, group, f.pool)
		if err != nil {
			return nil, err
		}
		poolCode = pool.ProvisioningCode()
	}
	switch d.kind {
	case "plans":
		if len(group.CloudIDs) != 1 {
			return nil, fmt.Errorf("plan discovery requires a single cloud. Set cloud_id on the provider for a group with multiple clouds")
		}
		it, err := d.client.GetInstanceTypeByCode(ctx, f.instanceType)
		if err != nil {
			return nil, err
		}
		if it.DefaultLayoutID == nil {
			return nil, fmt.Errorf("instance type %q has no default layout", f.instanceType)
		}
		plans, err := d.client.ListServicePlans(ctx, group.CloudIDs[0], *it.DefaultLayoutID, group.ID, poolCode)
		if err != nil {
			return nil, err
		}
		for _, p := range plans {
			rows = append(rows, inventoryRow{p.ID, p.Name, map[string]attr.Value{"code": optionalString(p.Code), "max_cpu": maybeInt64(p.MaxCPU), "max_memory": maybeInt64(p.MaxMemory), "max_storage": maybeInt64(p.MaxStorage)}})
		}
	case "networks", "routers":
		var scopedIDs map[int64]bool
		if d.kind == "networks" || group != nil || poolCode != "" || (d.defaults != nil && d.defaults.CloudID > 0) {
			scopedIDs = map[int64]bool{}
			networks, err := d.client.ListNetworks(ctx)
			if err != nil {
				return nil, err
			}
			for _, n := range networks {
				g := n.Group
				if g.ID == 0 && g.Name == "" {
					g = n.Site
				}
				code := n.ZonePool.Code
				if code == "" && n.ZonePool.ID > 0 {
					code = fmt.Sprintf("pool-%d", n.ZonePool.ID)
				}
				if d.defaults != nil && d.defaults.CloudID > 0 && n.Zone.ID != d.defaults.CloudID {
					continue
				}
				if !matchesGroup(group, g) || (poolCode != "" && poolCode != client.NormalizeResourcePoolID(code)) {
					continue
				}
				scopedIDs[n.ID] = true
				if d.kind == "networks" {
					rows = append(rows, inventoryRow{n.ID, n.Name, map[string]attr.Value{
						"cidr": optionalString(n.CIDR), "gateway": optionalString(n.Gateway), "status": optionalString(n.Status), "cloud_id": int64ValueOrNull(n.Zone.ID), "resource_pool_id": int64ValueOrNull(n.ZonePool.ID),
					}})
				}
			}
		}
		if d.kind == "routers" {
			return d.routerInventory(ctx, scopedIDs)
		}
	case "instance", "instances":
		var instances []client.Instance
		if f.id > 0 {
			vm, err := d.client.GetInstance(ctx, f.id)
			if err != nil {
				return nil, err
			}
			instances = []client.Instance{*vm}
		} else {
			var err error
			instances, err = d.client.ListInstances(ctx)
			if err != nil {
				return nil, err
			}
		}
		for _, vm := range instances {
			if f.name != "" && vm.Name != f.name {
				continue
			}
			if f.name != "" {
				detail, err := d.client.GetInstance(ctx, vm.ID)
				if err != nil {
					return nil, err
				}
				vm = *detail
			}
			if d.defaults != nil && d.defaults.CloudID > 0 && vm.Cloud.ID != d.defaults.CloudID {
				continue
			}
			code := ""
			if value := vm.Config.ResourcePoolID; value != nil {
				code = client.NormalizeResourcePoolID(fmt.Sprint(value))
			}
			if !matchesGroup(group, vm.Group) || (poolCode != "" && poolCode != code) {
				continue
			}
			ids := []int64{}
			if vm.NetworkID > 0 {
				ids = append(ids, vm.NetworkID)
			}
			ids = append(ids, vm.AdditionalNetworkIDs...)
			networks, diags := types.ListValueFrom(ctx, types.Int64Type, ids)
			if diags.HasError() {
				return nil, fmt.Errorf("invalid network IDs for instance %d: %v", vm.ID, diags)
			}
			rows = append(rows, inventoryRow{vm.ID, vm.Name, map[string]attr.Value{
				"status": optionalString(vm.Status), "type": optionalString(vm.Type), "plan": optionalString(vm.Plan.Name),
				"private_ip": optionalString(vm.IPAddress), "public_ip": optionalString(vm.ExternalIP), "group_id": int64ValueOrNull(vm.Group.ID),
				"cloud_id": int64ValueOrNull(vm.Cloud.ID), "resource_pool_id": optionalString(code), "network_ids": networks,
			}})
		}
	}
	return rows, nil
}

func matchesGroup(group *client.Group, ref client.ObjectRef) bool {
	return group == nil || ref.ID == group.ID || (ref.ID == 0 && ref.Name == group.Name)
}

// Router responses omit the project. A scoped lookup requires a matching
// internal interface. The gateway may be shared across unrelated projects.
func (d *discoverySource) routerInventory(ctx context.Context, scopedIDs map[int64]bool) ([]inventoryRow, error) {
	routers, err := d.client.ListRouters(ctx)
	if err != nil {
		return nil, err
	}
	var rows []inventoryRow
	for _, r := range routers {
		if r.Interfaces == nil && scopedIDs != nil {
			detail, err := d.client.GetRouter(ctx, r.ID)
			if err != nil {
				return nil, err
			}
			r = *detail
		}
		ids := r.InternalNetworkIDs()
		matched := scopedIDs == nil
		for _, id := range ids {
			if scopedIDs[id] {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		networks, diags := types.ListValueFrom(ctx, types.Int64Type, append([]int64{}, ids...))
		if diags.HasError() {
			return nil, fmt.Errorf("invalid network IDs for router %d: %v", r.ID, diags)
		}
		rows = append(rows, inventoryRow{r.ID, r.Name, map[string]attr.Value{
			"network_ids": networks,
			"status":      optionalString(r.Status), "enabled": types.BoolValue(bool(r.Enabled)), "external_ip": optionalString(r.ExternalIP), "external_network": optionalString(r.ExternalNetwork.Name),
		}})
	}
	return rows, nil
}

func (d *dataSourceBase) discoveryGroup(ctx context.Context, name string) (*client.Group, error) {
	var group *client.Group
	if name != "" {
		var err error
		group, err = d.client.GetGroupByName(ctx, name)
		if err != nil {
			return nil, err
		}
		if d.defaults != nil && d.defaults.CloudID > 0 {
			if !slices.Contains(group.CloudIDs, d.defaults.CloudID) {
				return nil, fmt.Errorf("provider cloud is not in the selected group")
			}
			group.CloudIDs = []int64{d.defaults.CloudID}
		}
		if group.Name != name || group.ID <= 0 {
			return nil, fmt.Errorf("cannot resolve group %q", name)
		}
	}
	return group, nil
}
func (d *dataSourceBase) discoveryPool(ctx context.Context, group *client.Group, name string) (*client.ResourcePool, error) {
	if group == nil || len(group.CloudIDs) != 1 || group.CloudIDs[0] <= 0 {
		return nil, fmt.Errorf("resource_pool requires a group with one cloud. Set group and use the provider cloud_id to select a cloud if needed")
	}
	pools, err := d.client.ListResourcePools(ctx, group.CloudIDs[0], group.ID)
	if err != nil {
		return nil, err
	}
	var match *client.ResourcePool
	for i, p := range pools {
		if p.Name == name || p.ProvisioningCode() == name {
			if match != nil {
				return nil, fmt.Errorf("ambiguous project %q, use a unique pool code", name)
			}
			match = &pools[i]
		}
	}
	if match == nil || match.ID <= 0 {
		return nil, fmt.Errorf("project %q not found", name)
	}
	return match, nil
}
