package provider

import (
	"context"
	"strconv"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

var _ resource.Resource = &securityGroupResource{}
var _ resource.ResourceWithConfigure = &securityGroupResource{}
var _ resource.ResourceWithImportState = &securityGroupResource{}

type securityGroupResource struct {
	provisioningBase
}

type securityGroupResourceModel struct {
	ExternalID  types.String `tfsdk:"external_id"`
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Active      types.Bool   `tfsdk:"active"`
	Enabled     types.Bool   `tfsdk:"enabled"`
}

func NewSecurityGroupResource() resource.Resource {
	return &securityGroupResource{}
}

func (r *securityGroupResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_security_group"
}

func (r *securityGroupResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = rschema.Schema{
		Description: "Manages an MTN Cloud security group.",
		Attributes: map[string]rschema.Attribute{
			"external_id": rschema.StringAttribute{Computed: true, Description: "Cloud UUID for rules referencing this group, when one available location can be verified."},
			"id":          computedIDAttribute("Numeric identifier of the security group."),
			"name":        rschema.StringAttribute{Required: true, Description: "Name of the security group."},
			"description": rschema.StringAttribute{Optional: true, Description: "Human-readable description of the security group."},
			"active":      rschema.BoolAttribute{Optional: true, Computed: true, PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}, Description: "Whether the security group is active. Defaults to true on creation. Omit to preserve the observed setting on existing groups."},
			"enabled":     rschema.BoolAttribute{Computed: true, Description: "Whether the security group is enabled."},
		},
	}
}

func (r *securityGroupResource) checkScope(d *diag.Diagnostics) {
	if r.defaults == nil {
		return
	}
	if r.defaults.ResourcePool != "" && r.defaults.Group == "" {
		d.AddError("Missing security group placement", "Set provider group alongside project or resource_pool. MTN Cloud requires a group to identify the target cloud and project.")
	}
	if r.defaults.Group != "" && r.defaults.ResourcePool == "" {
		d.AddWarning("Security group has no project", "Group alone does not select a security group location. Set project or resource_pool for cloud placement.")
	}
}

func (r *securityGroupResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if r.checkSpendingPlan(ctx, req, resp) {
		return
	}
	if !req.Plan.Raw.IsNull() && req.State.Raw.IsNull() {
		r.checkScope(&resp.Diagnostics)
	}
}

func (r *securityGroupResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.spendingBlocked(ctx, &resp.Diagnostics) {
		return
	}
	var plan securityGroupResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	r.checkScope(&resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	input := plan.input()
	if plan.Active.IsUnknown() || plan.Active.IsNull() {
		input.Active = true
	}
	if r.defaults != nil && r.defaults.Group != "" && r.defaults.ResourcePool != "" {
		scope, err := resolveRouterScope(ctx, r.client, r.defaults, "", "", 0)
		if err != nil {
			opError(&resp.Diagnostics, "Resolve", "Security Group Project", err)
			return
		}
		input.CloudID, input.ResourcePoolID = scope.CloudID, scope.Pool.ID
	}
	sg, err := r.client.CreateSecurityGroup(ctx, input)
	if err == nil && sg != nil && input.ResourcePoolID > 0 {
		wait, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		sg, err = r.client.WaitForGroupLocation(wait, sg, input.ResourcePoolID)
	}
	if sg != nil {
		setSecurityGroupState(&plan, sg)
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
	if err != nil {
		opError(&resp.Diagnostics, "Create", "Security Group", err)
	}
}

func (m securityGroupResourceModel) input() client.SecurityGroupInput {
	return client.SecurityGroupInput{Name: m.Name.ValueString(), Description: m.Description.ValueString(), Active: m.Active.ValueBool()}
}

func (r *securityGroupResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state securityGroupResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, ok := parseID(state.ID, "Security Group", &resp.Diagnostics)
	if !ok {
		return
	}
	sg, err := r.client.GetSecurityGroup(ctx, id)
	if handleReadError(ctx, err, "Security Group", &resp.State, &resp.Diagnostics) {
		return
	}
	setSecurityGroupState(&state, sg)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *securityGroupResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan securityGroupResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, ok := parseID(plan.ID, "Security Group", &resp.Diagnostics)
	if !ok {
		return
	}
	if plan.Active.IsUnknown() || plan.Active.IsNull() {
		resp.Diagnostics.AddError("Unknown security group activation", "Set active explicitly because MTN Cloud did not return the current value.")
		return
	}
	sg, err := r.client.UpdateSecurityGroup(ctx, id, plan.input())
	if err != nil {
		opError(&resp.Diagnostics, "Update", "Security Group", err)
		return
	}
	setSecurityGroupState(&plan, sg)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *securityGroupResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state securityGroupResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, ok := parseID(state.ID, "Security Group", &resp.Diagnostics)
	if !ok {
		return
	}
	if err := r.client.DeleteSecurityGroup(ctx, id); err != nil && !client.IsNotFound(err) {
		opError(&resp.Diagnostics, "Delete", "Security Group", err)
	}
}

func (r *securityGroupResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, pathRootID(), req, resp)
}

func setSecurityGroupState(data *securityGroupResourceModel, sg *client.SecurityGroup) {
	data.ExternalID = optionalString(sg.CloudGroupID())
	data.ID = types.StringValue(strconv.FormatInt(sg.ID, 10))
	data.Name = types.StringValue(sg.Name)
	// MTN omits empty descriptions. Preserve explicit "" without masking a
	// previously nonempty value cleared outside Terraform.
	if !data.Description.Equal(types.StringValue(sg.Description)) {
		data.Description = optionalString(sg.Description)
	}
	data.Active = maybeBool(sg.Active)
	data.Enabled = maybeBool(sg.Enabled)
}
