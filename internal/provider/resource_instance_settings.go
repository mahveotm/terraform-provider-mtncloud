package provider

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type instanceSettingsResource struct{ resourceBase }
type instanceSettings struct {
	Plan        types.String `tfsdk:"plan"`
	Groups      types.Set    `tfsdk:"security_groups"`
	Disks       types.Set    `tfsdk:"data_volumes"`
	Pool        types.String `tfsdk:"floating_ip_pool"`
	Address     types.String `tfsdk:"managed_floating_ip"`
	Trigger     types.String `tfsdk:"restart_trigger"`
	Timeout     types.Int64  `tfsdk:"timeout_minutes"`
	ID          types.String `tfsdk:"id"`
	InstanceID  types.String `tfsdk:"instance_id"`
	Description types.String `tfsdk:"description"`
	Labels      types.Set    `tfsdk:"labels"`
	Tags        types.Map    `tfsdk:"tags"`
	Power       types.String `tfsdk:"power_state"`
}

func NewInstanceSettingsResource() resource.Resource { return &instanceSettingsResource{} }

func (*instanceSettingsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_instance_settings"
}

func (*instanceSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Manages selected settings on an existing VM. Omitted settings remain unchanged, including settings removed from configuration. Provider default labels and tags do not apply. Destroy leaves the VM intact. Avoid managing the same VM with `mtncloud_instance`.", Attributes: map[string]schema.Attribute{
		"plan":            schema.StringAttribute{Optional: true, Computed: true, Description: "Exact project plan name. Resizing requires a running single-server VM with a verified primary network, no additional interfaces and no data disks. Plan for a restart."},
		"timeout_minutes": schema.Int64Attribute{Optional: true, Validators: []validator.Int64{int64validator.Between(1, 120)}, Description: "Apply timeout in minutes, from 1 to 120. Defaults to 30."},
		"security_groups": schema.SetAttribute{Optional: true, ElementType: types.StringType, Description: "Replace non-default groups by name. An empty set retains only the project default. Omit to stop managing."},
		"data_volumes": schema.SetNestedAttribute{Optional: true, Description: "Complete data disk set. Add disks or enlarge by name on a running single-server VM. Back up first. Omitting the set leaves disks unchanged.", NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
			"name":    schema.StringAttribute{Required: true, Description: "Disk name used to match an existing data disk."},
			"size_gb": schema.Int64Attribute{Required: true, Description: "Desired disk size in GiB. Existing disks can only grow."},
		}}},
		"floating_ip_pool":    schema.StringAttribute{Optional: true, Description: "Attach from a pool. Set to an empty string to detach only a provider-attached IP. Omit to relinquish management without detaching."},
		"managed_floating_ip": schema.StringAttribute{Computed: true, Description: "Address attached through this resource."},
		"restart_trigger":     schema.StringAttribute{Optional: true, Description: "Change an existing value to request a restart. First assignment establishes a baseline."},
		"id":                  schema.StringAttribute{Computed: true, Description: "Instance ID."},
		"instance_id":         schema.StringAttribute{Required: true, Description: "Existing numeric VM ID. Changing it leaves the previous VM unchanged and adopts the new one.", Validators: []validator.String{stringvalidator.RegexMatches(regexp.MustCompile("^[1-9][0-9]*$"), "must be a positive instance ID")}, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
		"description":         schema.StringAttribute{Optional: true, Computed: true, Description: "VM description. Use an empty string to clear it."},
		"labels":              schema.SetAttribute{Optional: true, Computed: true, ElementType: types.StringType, Description: "Replace all labels. Use [] to clear."},
		"tags":                schema.MapAttribute{Optional: true, Computed: true, ElementType: types.StringType, Description: "Replace all tags. Use {} to clear."},
		"power_state":         schema.StringAttribute{Optional: true, Computed: true, Description: "Desired VM power state (`running`, `stopped` or `suspended`). Stopping or suspending interrupts service.", Validators: []validator.String{stringvalidator.OneOf("running", "stopped", "suspended")}},
	}}
}

func (s *instanceSettings) observe(ctx context.Context, vm *client.Instance, d *diag.Diagnostics) {
	s.ID = s.InstanceID
	s.Description = types.StringValue(vm.Description)
	labels, ld := types.SetValueFrom(ctx, types.StringType, append([]string{}, vm.Labels...))
	d.Append(ld...)
	s.Labels = labels
	tags := map[string]string{}
	for _, t := range vm.Tags {
		tags[t.Name] = t.Value
	}
	values, td := types.MapValueFrom(ctx, types.StringType, tags)
	d.Append(td...)
	s.Tags = values
	s.Power = optionalString(vm.PowerState())
	s.Plan = optionalString(vm.Plan.Name)
	if !s.Disks.IsNull() {
		if vm.DataVolumes == nil {
			d.AddError("Missing disk inventory", "Cannot confirm data volumes.")
			return
		}
		m := instanceResourceModel{DataVolumes: types.SetUnknown(volumeType)}
		d.Append(m.observeAttachments(ctx, vm)...)
		s.Disks = m.DataVolumes
	}
}

func (r *instanceSettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var s instanceSettings
	resp.Diagnostics.Append(req.State.Get(ctx, &s)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, ok := parseID(s.InstanceID, "Instance", &resp.Diagnostics)
	if !ok {
		return
	}
	vm, err := r.client.GetInstance(ctx, id)
	if handleReadError(ctx, err, "Instance", &resp.State, &resp.Diagnostics) {
		return
	}
	s.observe(ctx, vm, &resp.Diagnostics)
	r.groups(ctx, &s, vm, &resp.Diagnostics)
	if !s.Address.IsNull() && vm.ExternalIP != s.Address.ValueString() {
		if vm.ExternalIP != "" {
			resp.Diagnostics.AddError("Floating address changed", "Inspect the replacement address before continuing.")
			return
		}
		s.Address = types.StringNull()
		s.Pool = types.StringNull()
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &s)...)
}

func (r *instanceSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.apply(ctx, req.Config, instanceSettings{}, &resp.State, &resp.Diagnostics)
}

func (r *instanceSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var prior instanceSettings
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if !resp.Diagnostics.HasError() {
		r.apply(ctx, req.Config, prior, &resp.State, &resp.Diagnostics)
	}
}

func (r *instanceSettingsResource) apply(ctx context.Context, config tfsdk.Config, prior instanceSettings, state *tfsdk.State, d *diag.Diagnostics) {

	var want instanceSettings
	d.Append(config.Get(ctx, &want)...)
	if d.HasError() {
		return
	}
	minutes := want.Timeout.ValueInt64()
	if minutes == 0 {
		minutes = 30
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(minutes)*time.Minute)
	defer cancel()
	id, ok := parseID(want.InstanceID, "Instance", d)
	if !ok {
		return
	}
	vm, err := r.client.GetInstance(ctx, id)
	if err != nil {
		opError(d, "Read", "Instance", err)
		return
	}
	ctx = r.client.WithPlacement(ctx, vm.Group.ID, vm.Cloud.ID, vm.Config.ResourcePoolID)
	got := want
	got.Address = prior.Address
	got.Trigger = prior.Trigger
	got.observe(ctx, vm, d)
	if d.HasError() {
		return
	}
	r.groups(ctx, &got, vm, d)
	if d.HasError() {
		return
	}
	if err := r.change(ctx, vm, want, &got, prior, func() error {
		got.Trigger = want.Trigger
		d.Append(state.Set(context.WithoutCancel(ctx), &got)...)
		if d.HasError() {
			return fmt.Errorf("restart accepted but trigger checkpoint failed")
		}
		return nil
	}); err != nil {
		opError(d, "Change", "Instance settings", err)
		return
	}
	got.Trigger = want.Trigger
	d.Append(state.Set(ctx, &got)...)
	if d.HasError() {
		return
	}
	vm, err = r.client.GetInstance(ctx, id)
	if err != nil {
		opError(d, "Refresh", "Instance", err)
		return
	}
	var input client.UpdateInstanceInput
	if !want.Description.IsNull() && !want.Description.Equal(got.Description) {
		input.Description = want.Description.ValueStringPointer()
	}
	if !want.Labels.IsNull() && !want.Labels.Equal(got.Labels) {
		input.Labels = []string{}
		d.Append(want.Labels.ElementsAs(ctx, &input.Labels, false)...)
	}
	if !want.Tags.IsNull() && !want.Tags.Equal(got.Tags) {
		d.Append(want.Tags.ElementsAs(ctx, &input.Tags, false)...)
	}
	if d.HasError() {
		return
	}
	if !want.Power.IsNull() && vm.PowerState() == "" && (vm.Status != "suspending" || want.Power.ValueString() != "suspended") {
		d.AddError("Instance power state is unsettled", "Wait for the previous operation to finish before applying these settings.")
		return
	}
	if err := r.client.UpdateInstance(ctx, id, input); err != nil {
		opError(d, "Update", "Instance", err)
		return
	}
	// Preserve the identity even if power management or confirmation fails.
	d.Append(state.Set(ctx, &got)...)
	if d.HasError() {
		return
	}
	if !want.Power.IsNull() {
		if _, err := r.client.SetInstancePower(ctx, vm, want.Power.ValueString()); err != nil {
			opError(d, "Power", "Instance", err)
			return
		}
	}
	vm, err = r.client.GetInstance(ctx, id)
	if err != nil {
		opError(d, "Refresh", "Instance", err)
		return
	}
	got.observe(ctx, vm, d)
	r.groups(ctx, &got, vm, d)
	d.Append(state.Set(ctx, &got)...)
	if (!want.Plan.IsNull() && !want.Plan.Equal(got.Plan)) || !want.Groups.Equal(got.Groups) || !want.Disks.Equal(got.Disks) || (!want.Description.IsNull() && !want.Description.Equal(got.Description)) ||
		(!want.Labels.IsNull() && !want.Labels.Equal(got.Labels)) ||
		(!want.Tags.IsNull() && !want.Tags.Equal(got.Tags)) ||
		(!want.Power.IsNull() && !want.Power.Equal(got.Power)) {
		d.AddError("Instance settings not confirmed", "Refresh and review the instance before retrying.")
	}
}

// This resource never owns the instance or rolls back previously applied settings.
func (*instanceSettingsResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
}

func (*instanceSettingsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("instance_id"), req, resp)
}

func (r *instanceSettingsResource) groups(ctx context.Context, s *instanceSettings, vm *client.Instance, d *diag.Diagnostics) {
	if s.Groups.IsNull() {
		return
	}
	names, err := r.client.InstanceSecurityGroups(ctx, vm.ID)
	if err != nil {
		opError(d, "Read", "Security groups", err)
		return
	}
	v, diags := types.SetValueFrom(ctx, types.StringType, append([]string{}, names...))
	d.Append(diags...)
	s.Groups = v
}

func (r *instanceSettingsResource) change(ctx context.Context, vm *client.Instance, w instanceSettings, g *instanceSettings, p instanceSettings, accepted func() error) error {
	resize := !w.Plan.IsNull() && !w.Plan.Equal(g.Plan)
	disks := !w.Disks.Equal(g.Disks)
	groups := !w.Groups.Equal(g.Groups)
	address := !w.Pool.IsNull() && !w.Pool.Equal(p.Pool)
	restart := !p.Trigger.IsNull() && !w.Trigger.IsNull() && !w.Trigger.Equal(p.Trigger)
	n := 0
	for _, changed := range []bool{resize, disks, groups, address, restart} {
		if changed {
			n++
		}
	}
	if w.Pool.IsNull() {
		g.Address = types.StringNull()
	}
	if n == 0 {
		if !w.Pool.IsNull() && vm.ExternalIP != p.Address.ValueString() {
			return fmt.Errorf("floating IP changed, refresh before applying")
		}
		return nil
	}
	if n > 1 || (!w.Power.IsNull() && !w.Power.Equal(g.Power)) {
		return fmt.Errorf("apply resize, disk, security group, floating IP, restart and power changes separately")
	}
	if len(vm.Containers) != 1 || vm.Containers[0] <= 0 || vm.PowerState() != "running" {
		return fmt.Errorf("operation requires a running single-server VM")
	}
	pool := client.NormalizeResourcePoolID(fmt.Sprint(vm.Config.ResourcePoolID))
	switch {
	case resize:
		if vm.DataVolumes == nil || len(vm.DataVolumes) > 0 || vm.AdditionalNetworkIDs == nil || len(vm.AdditionalNetworkIDs) > 0 || vm.NetworkID <= 0 {
			return fmt.Errorf("plan changes require a verified primary network with no additional interfaces or data disks")
		}
		site := vm.Site.ID
		if site == 0 {
			site = vm.Group.ID
		}
		if vm.Config.ResourcePoolID == nil || pool == "" || vm.Plan.ID <= 0 {
			return fmt.Errorf("incomplete plan or project identity")
		}
		plans, err := r.client.ListServicePlans(ctx, vm.Cloud.ID, vm.Layout.ID, site, pool)
		if err != nil {
			return err
		}
		var id int64
		for _, plan := range plans {
			if plan.Name == w.Plan.ValueString() {
				if id != 0 {
					return fmt.Errorf("ambiguous plan")
				}
				id = plan.ID
			}
		}
		if id <= 0 {
			return fmt.Errorf("unknown project plan")
		}
		if err = r.client.ResizeInstance(ctx, vm.ID, id); err != nil {
			return err
		}
		return r.client.WaitForInstancePlan(ctx, vm.ID, id)
	case disks:
		m := instanceResourceModel{DataVolumes: w.Disks}
		_, vols, d := m.attachments(ctx)
		if d.HasError() {
			return fmt.Errorf("invalid disk names or sizes")
		}
		before := client.InstanceAttachments{Primary: vm.NetworkID, Networks: vm.AdditionalNetworkIDs, Disks: vm.DataVolumes}
		after := before
		after.Disks = vols
		return r.client.GrowInstanceDisks(ctx, vm.ID, vm.Plan.ID, before, after)
	case groups:
		var names []string
		if w.Groups.ElementsAs(ctx, &names, false).HasError() {
			return fmt.Errorf("invalid group name")
		}
		ids, err := r.client.ResolveInstanceGroups(ctx, vm.Cloud.ID, pool, names)
		if err != nil {
			return err
		}
		return r.client.SetInstanceSecurityGroups(ctx, vm.ID, ids)
	case address:
		if w.Pool.ValueString() == "" && p.Address.IsNull() {
			return fmt.Errorf("no managed IP to detach")
		}
		updated, err := r.client.SetFloatingIP(ctx, vm, p.Address.ValueString(), w.Pool.ValueString())
		if err != nil {
			return err
		}
		g.Address = optionalString(updated.ExternalIP)
	case restart:
		return r.client.RestartInstance(ctx, vm, accepted)
	}
	return nil
}
