package provider

import (
	"context"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type powerScheduleResource struct{ resourceBase }
type powerScheduleModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Timezone    types.String `tfsdk:"timezone"`
	Enabled     types.Bool   `tfsdk:"enabled"`
	StopOnly    types.Bool   `tfsdk:"stop_only"`
	Hours       types.Map    `tfsdk:"hours"`
}

func NewPowerScheduleResource() resource.Resource { return &powerScheduleResource{} }

func (r *powerScheduleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_power_schedule"
}

func (r *powerScheduleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = rschema.Schema{
		Description: "Manage a weekly VM power schedule. Review all attached VMs before enabling or editing it. Detach every VM before deleting the schedule.",
		Attributes: map[string]rschema.Attribute{
			"id":          computedIDAttribute("Numeric power schedule ID."),
			"name":        rschema.StringAttribute{Required: true, Description: "Schedule name."},
			"description": rschema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString(""), Description: "Schedule description."},
			"timezone":    rschema.StringAttribute{Required: true, Description: "IANA time zone, for example Africa/Lagos."},
			"enabled":     rschema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Activate automatic power changes. Defaults to false."},
			"stop_only":   rschema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Only stop VMs, without automatic starts. Defaults to false."},
			"hours":       rschema.MapAttribute{Required: true, ElementType: types.StringType, Description: "Running hours by lowercase weekday in HH:MM-HH:MM format. An omitted day runs all day. Use 00:00-00:00 for a full day off. End times can reach 24:00."},
		},
	}
}

func (m powerScheduleModel) input(ctx context.Context, d *diag.Diagnostics) client.PowerSchedule {
	in := client.PowerSchedule{
		Name: m.Name.ValueString(), Description: m.Description.ValueString(),
		Enabled: m.Enabled.ValueBool(), StopOnly: m.StopOnly.ValueBool(),
		Timezone: m.Timezone.ValueString(),
	}
	d.Append(m.Hours.ElementsAs(ctx, &in.Hours, false)...)
	return in
}

func (r *powerScheduleResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m powerScheduleModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() || m.Hours.IsUnknown() || m.Hours.IsNull() || m.Name.IsUnknown() || m.Timezone.IsUnknown() {
		return
	}
	for _, value := range m.Hours.Elements() {
		if value.IsUnknown() {
			return
		}
	}
	if err := m.input(ctx, &resp.Diagnostics).Validate(); err != nil {
		resp.Diagnostics.AddError("Invalid power schedule", err.Error())
	}
}

func (r *powerScheduleResource) save(ctx context.Context, plan tfsdk.Plan, state *tfsdk.State, d *diag.Diagnostics, create bool) {
	var m powerScheduleModel
	d.Append(plan.Get(ctx, &m)...)
	if d.HasError() {
		return
	}
	in := m.input(ctx, d)
	if d.HasError() {
		return
	}
	op := "Create"
	if !create {
		op = "Update"
		id, ok := parseID(m.ID, "Power Schedule", d)
		if !ok {
			return
		}
		if id <= 0 {
			d.AddError("Invalid power schedule ID", "Expected a positive ID.")
			return
		}
		in.ID = id
	}
	id, err := r.client.SavePowerSchedule(ctx, in)
	if err != nil {
		opError(d, op, "Power Schedule", err)
		if !create || id <= 0 {
			return
		}
	}
	m.ID = types.StringValue(strconv.FormatInt(id, 10))
	d.Append(state.Set(ctx, &m)...)
}

func (r *powerScheduleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.save(ctx, req.Plan, &resp.State, &resp.Diagnostics, true)
}

func (r *powerScheduleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.save(ctx, req.Plan, &resp.State, &resp.Diagnostics, false)
}

func (r *powerScheduleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m powerScheduleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, ok := parseID(m.ID, "Power Schedule", &resp.Diagnostics)
	if !ok {
		return
	}
	s, err := r.client.GetPowerSchedule(ctx, id)
	if handleReadError(ctx, err, "Power Schedule", &resp.State, &resp.Diagnostics) {
		return
	}
	m.Name = types.StringValue(s.Name)
	m.Description = types.StringValue(s.Description)
	m.Timezone = types.StringValue(s.Timezone)
	m.Enabled = types.BoolValue(s.Enabled)
	m.StopOnly = types.BoolValue(s.StopOnly)
	hours, d := types.MapValueFrom(ctx, types.StringType, s.Hours)
	resp.Diagnostics.Append(d...)
	m.Hours = hours
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *powerScheduleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m powerScheduleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, ok := parseID(m.ID, "Power Schedule", &resp.Diagnostics)
	if !ok {
		return
	}
	if err := r.client.DeletePowerSchedule(ctx, id); err != nil && !client.IsNotFound(err) {
		opError(&resp.Diagnostics, "Delete", "Power Schedule", err)
	}
}

func (r *powerScheduleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, pathRootID(), req, resp)
}
