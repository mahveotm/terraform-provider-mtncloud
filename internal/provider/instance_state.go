package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

func (r *instanceResource) refreshInstance(ctx context.Context, m *instanceResourceModel, vm *client.Instance) diag.Diagnostics {
	var diags diag.Diagnostics
	importing := m.Name.IsNull()
	setInstanceObservedState(m, vm)
	m.Name = mergeAPIString(m.Name, vm.Name)
	m.Type = mergeAPIString(m.Type, vm.Type)
	if vm.Plan.Name != "" || vm.Plan.Code != "" {
		m.Plan = referenceName(m.Plan, vm.Plan)
	} else if vm.Plan.ID > 0 && m.PlanID.ValueInt64() != vm.Plan.ID {
		m.Plan = types.StringValue(fmt.Sprint(vm.Plan.ID))
	}
	if vm.Plan.ID > 0 {
		m.PlanID = types.Int64Value(vm.Plan.ID)
	}
	if vm.Cloud.ID > 0 {
		m.CloudID = types.Int64Value(vm.Cloud.ID)
	}
	if vm.Group.ID > 0 {
		m.GroupID = types.Int64Value(vm.Group.ID)
	}
	if vm.Layout.ID > 0 {
		m.LayoutID = types.Int64Value(vm.Layout.ID)
	}
	var pool client.ObjectRef
	if value := vm.Config["resourcePoolId"]; value != nil && fmt.Sprint(value) != "" {
		pool.Code = client.NormalizeResourcePoolID(fmt.Sprint(value))
		m.ResourcePoolID = types.StringValue(pool.Code)
	}
	if zone, ok := vm.Config["availabilityZone"].(string); ok && zone != "" {
		m.AvailabilityZone = types.StringValue(zone)
	}
	if create, ok := vm.Config["createUser"].(bool); ok {
		m.CreateUser = types.BoolValue(create)
	}
	if disabled, ok := vm.Config["noAgent"].(bool); ok {
		m.InstallAgent = types.BoolValue(!disabled)
	} else if m.InstallAgent.IsNull() {
		m.InstallAgent = types.BoolValue(true)
	}
	if importing {
		if m.CreateUser.IsNull() {
			m.CreateUser = types.BoolValue(true)
		}
		m.WaitForReady = types.BoolValue(true)
	}
	if importing && (vm.Name == "" || vm.Type == "" || m.Plan.IsNull() || (vm.Group.Name == "" && vm.Group.ID == 0)) {
		diags.AddError("Incomplete instance response", fmt.Sprintf("Cannot safely import instance %d without its name, type, plan and group. Check the instance details and permissions before retrying.", vm.ID))
		return diags
	}
	// A failed build can have no networking or no longer have a usable pool.
	// Keep its saved identity available for cleanup.
	if !importing && (vm.Status == "failed" || vm.Status == "error" || vm.Status == "provisioning") {
		return diags
	}
	if err := r.placementNames(ctx, vm.Group, pool, m.CloudID.ValueInt64(), &m.Group, &m.ResourcePool); err != nil {
		opError(&diags, "Resolve", "Instance Placement", err)
		return diags
	}
	if m.Description.ValueString() != vm.Description {
		m.Description = optionalString(vm.Description)
	}
	if !strings.EqualFold(m.Environment.ValueString(), vm.Environment) {
		m.Environment = optionalString(vm.Environment)
	}
	diags.Append(r.refreshMetadata(ctx, m, vm)...)
	groups, err := r.client.InstanceSecurityGroups(ctx, vm.ID)
	if err != nil {
		opError(&diags, "Read", "Instance Security Groups", err)
		return diags
	}
	// The API returns membership, not the primary/additional split. Preserve
	// that split when possible and import a sole custom group as primary.
	primary := m.SecurityGroup.ValueString()
	if importing && len(groups) == 1 {
		primary = groups[0]
	}
	if i := slices.Index(groups, primary); i >= 0 {
		groups = slices.Delete(groups, i, i+1)
	} else {
		primary = "default"
	}
	m.SecurityGroup = types.StringValue(primary)
	additional, d := observedList(ctx, m.SecurityGroups, groups)
	m.SecurityGroups = additional
	diags.Append(d...)
	return diags
}

func (m instanceResourceModel) groupNames(ctx context.Context) []string {
	names := stringList(ctx, m.SecurityGroups)
	if name := m.SecurityGroup.ValueString(); name != "" && name != "default" {
		names = append(names, name)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// Send only changed fields. Clearing a value needs an explicit empty string
// or collection, while nil leaves that field untouched.
func (m instanceResourceModel) metadataChanges(ctx context.Context, state instanceResourceModel) client.UpdateInstanceInput {
	var changes client.UpdateInstanceInput
	if !m.Description.Equal(state.Description) {
		v := m.Description.ValueString()
		changes.Description = &v
	}
	if !m.Environment.Equal(state.Environment) {
		v := m.Environment.ValueString()
		changes.Environment = &v
	}
	if !m.LabelsAll.Equal(state.LabelsAll) {
		changes.Labels = append([]string{}, stringList(ctx, m.LabelsAll)...)
	}
	if !m.TagsAll.Equal(state.TagsAll) {
		changes.Tags = stringMap(ctx, m.TagsAll)
	}
	return changes
}

func (r *instanceResource) refreshMetadata(ctx context.Context, m *instanceResourceModel, vm *client.Instance) diag.Diagnostics {
	var diags diag.Diagnostics
	var d diag.Diagnostics
	m.Labels, m.LabelsAll, d = observedLabels(ctx, m.Labels, m.LabelsAll, r.defaults.DefaultLabels, vm.Labels)
	diags.Append(d...)
	explicit := stringMap(ctx, m.Tags)
	tags, all := map[string]string{}, map[string]string{}
	for _, tag := range vm.Tags {
		all[tag.Name] = tag.Value
		def, inherited := r.defaults.DefaultTags[tag.Name]
		if _, set := explicit[tag.Name]; set || !inherited || def != tag.Value {
			tags[tag.Name] = tag.Value
		}
	}
	if len(tags) > 0 || !m.Tags.IsNull() {
		m.Tags, d = types.MapValueFrom(ctx, types.StringType, tags)
		diags.Append(d...)
	}
	m.TagsAll, d = types.MapValueFrom(ctx, types.StringType, all)
	diags.Append(d...)
	return diags
}
