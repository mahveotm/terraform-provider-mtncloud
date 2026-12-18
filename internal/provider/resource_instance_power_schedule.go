package provider

import (
	"context"
	"regexp"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type instancePowerScheduleResource struct{ resourceBase }
type instancePowerScheduleModel struct {
	ID         types.String `tfsdk:"id"`
	InstanceID types.String `tfsdk:"instance_id"`
	ScheduleID types.String `tfsdk:"power_schedule_id"`
}

func NewInstancePowerScheduleResource() resource.Resource { return &instancePowerScheduleResource{} }

func (r *instancePowerScheduleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_instance_power_schedule"
}

func (r *instancePowerScheduleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	ids := []validator.String{stringvalidator.RegexMatches(regexp.MustCompile("^[1-9][0-9]*$"), "Use a positive numeric ID.")}
	resp.Schema = rschema.Schema{
		Description: "Assign one power schedule to a VM. Import any existing assignment first. Changing schedules updates the assignment in place. Destroy only detaches the managed schedule. Avoid setting power_state for the same VM.",
		Attributes: map[string]rschema.Attribute{
			"id":                computedIDAttribute("Instance ID."),
			"instance_id":       rschema.StringAttribute{Required: true, Validators: ids, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}, Description: "VM to schedule. Changing it replaces the assignment."},
			"power_schedule_id": rschema.StringAttribute{Required: true, Validators: ids, Description: "Power schedule to attach."},
		},
	}
}

func (r *instancePowerScheduleResource) write(ctx context.Context, prior *tfsdk.State, plan tfsdk.Plan, state *tfsdk.State, d *diag.Diagnostics) {
	var m instancePowerScheduleModel
	d.Append(plan.Get(ctx, &m)...)
	if d.HasError() {
		return
	}
	vm, ok := parseID(m.InstanceID, "Instance", d)
	if !ok {
		return
	}
	schedule, ok := parseID(m.ScheduleID, "Power Schedule", d)
	if !ok {
		return
	}
	var previous int64
	op := "Create"
	if prior != nil {
		op = "Update"
		var old instancePowerScheduleModel
		d.Append(prior.Get(ctx, &old)...)
		if d.HasError() {
			return
		}
		if !old.ID.Equal(m.InstanceID) {
			d.AddError("Unexpected instance change", "Moving a schedule to another VM requires replacement.")
			return
		}
		previous, ok = parseID(old.ScheduleID, "Power Schedule", d)
		if !ok {
			return
		}
	}
	accepted, err := r.client.ChangeInstancePowerSchedule(ctx, vm, previous, schedule)
	if err != nil {
		opError(d, op, "Instance Power Schedule", err)
		if !accepted {
			return
		}
	}
	m.ID = m.InstanceID
	d.Append(state.Set(ctx, &m)...)
}

func (r *instancePowerScheduleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.write(ctx, nil, req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *instancePowerScheduleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.write(ctx, &req.State, req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *instancePowerScheduleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m instancePowerScheduleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	vm, ok := parseID(m.ID, "Instance", &resp.Diagnostics)
	if !ok {
		return
	}
	actual, err := r.client.InstancePowerSchedule(ctx, vm)
	if handleReadError(ctx, err, "Instance Power Schedule", &resp.State, &resp.Diagnostics) {
		return
	}
	if actual == 0 {
		resp.State.RemoveResource(ctx)
		return
	}
	schedule := types.StringValue(strconv.FormatInt(actual, 10))
	if !m.ScheduleID.IsNull() && !m.ScheduleID.Equal(schedule) {
		resp.Diagnostics.AddWarning("Power schedule assignment changed", "The original assignment no longer exists. Terraform will refuse to overwrite the new assignment. Import it to resume management.")
		resp.State.RemoveResource(ctx)
		return
	}
	m.InstanceID = m.ID
	m.ScheduleID = schedule
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *instancePowerScheduleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m instancePowerScheduleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	vm, ok := parseID(m.ID, "Instance", &resp.Diagnostics)
	if !ok {
		return
	}
	schedule, ok := parseID(m.ScheduleID, "Power Schedule", &resp.Diagnostics)
	if !ok {
		return
	}
	if _, err := r.client.ChangeInstancePowerSchedule(ctx, vm, schedule, 0); err != nil {
		opError(&resp.Diagnostics, "Delete", "Instance Power Schedule", err)
	}
}

func (r *instancePowerScheduleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, pathRootID(), req, resp)
}
