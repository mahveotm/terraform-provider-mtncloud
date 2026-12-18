package provider

import (
	"context"
	"regexp"
	"time"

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
	resp.Schema = schema.Schema{Description: "Manage selected settings on an existing VM. Omitted fields are observed and left unchanged, including when removed from configuration. Provider default labels and tags do not apply. Destroy only stops managing settings and leaves the VM intact. Do not also manage the same VM with mtncloud_instance.", Attributes: map[string]schema.Attribute{
		"id":          schema.StringAttribute{Computed: true, Description: "Instance ID."},
		"instance_id": schema.StringAttribute{Required: true, Description: "Existing numeric VM ID. Changing it leaves the previous VM unchanged and adopts the new one.", Validators: []validator.String{stringvalidator.RegexMatches(regexp.MustCompile("^[1-9][0-9]*$"), "must be a positive instance ID")}, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
		"description": schema.StringAttribute{Optional: true, Computed: true, Description: "VM description. Use an empty string to clear it."},
		"labels":      schema.SetAttribute{Optional: true, Computed: true, ElementType: types.StringType, Description: "Replace all labels. Use [] to clear."},
		"tags":        schema.MapAttribute{Optional: true, Computed: true, ElementType: types.StringType, Description: "Replace all tags. Use {} to clear."},
		"power_state": schema.StringAttribute{Optional: true, Computed: true, Description: "Desired VM power state. Stopping or suspending interrupts service.", Validators: []validator.String{stringvalidator.OneOf("running", "stopped", "suspended")}},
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
	resp.Diagnostics.Append(resp.State.Set(ctx, &s)...)
}

func (r *instanceSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.apply(ctx, req.Config, &resp.State, &resp.Diagnostics)
}

func (r *instanceSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.apply(ctx, req.Config, &resp.State, &resp.Diagnostics)
}

func (r *instanceSettingsResource) apply(ctx context.Context, config tfsdk.Config, state *tfsdk.State, d *diag.Diagnostics) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	var want instanceSettings
	d.Append(config.Get(ctx, &want)...)
	if d.HasError() {
		return
	}
	id, ok := parseID(want.InstanceID, "Instance", d)
	if !ok {
		return
	}
	vm, err := r.client.GetInstance(ctx, id)
	if err != nil {
		opError(d, "Read", "Instance", err)
		return
	}
	got := want
	got.observe(ctx, vm, d)
	if d.HasError() {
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
	d.Append(state.Set(ctx, &got)...)
	if (!want.Description.IsNull() && !want.Description.Equal(got.Description)) ||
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
