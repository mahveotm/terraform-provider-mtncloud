package provider

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

var _ resource.Resource = &securityGroupRuleResource{}
var _ resource.ResourceWithConfigure = &securityGroupRuleResource{}
var _ resource.ResourceWithModifyPlan = &securityGroupRuleResource{}
var _ resource.ResourceWithImportState = &securityGroupRuleResource{}

type securityGroupRuleResource struct {
	resourceBase
}

type securityGroupRuleResourceModel struct {
	ID                   types.String `tfsdk:"id"`
	SecurityGroupID      types.String `tfsdk:"security_group_id"`
	Name                 types.String `tfsdk:"name"`
	Direction            types.String `tfsdk:"direction"`
	Policy               types.String `tfsdk:"policy"`
	Protocol             types.String `tfsdk:"protocol"`
	PortRange            types.String `tfsdk:"port_range"`
	DestinationPortRange types.String `tfsdk:"destination_port_range"`
	SourceType           types.String `tfsdk:"source_type"`
	Source               types.String `tfsdk:"source"`
	DestinationType      types.String `tfsdk:"destination_type"`
	Destination          types.String `tfsdk:"destination"`
	Ethertype            types.String `tfsdk:"ethertype"`
	Priority             types.Int64  `tfsdk:"priority"`
	Enabled              types.Bool   `tfsdk:"enabled"`
}

func NewSecurityGroupRuleResource() resource.Resource {
	return &securityGroupRuleResource{}
}

func (r *securityGroupRuleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_security_group_rule"
}

func (r *securityGroupRuleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = rschema.Schema{
		Description: "Manages a rule in an MTN Cloud security group.",
		Attributes: map[string]rschema.Attribute{
			"id": computedIDAttribute("Numeric identifier of the rule."),
			"security_group_id": rschema.StringAttribute{
				Required:      true,
				Description:   "ID of the security group this rule belongs to. Changing it forces a new rule.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": rschema.StringAttribute{
				Optional: true, Computed: true,
				Description:   "Human-readable name for the rule.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"direction": rschema.StringAttribute{
				Optional: true, Computed: true, Default: stringdefault.StaticString("ingress"),
				Description: "Traffic direction the rule applies to: `ingress` or `egress`. Defaults to `ingress`.",
				Validators:  []validator.String{stringvalidator.OneOf("ingress", "egress")},
			},
			"policy": rschema.StringAttribute{
				Optional: true, Computed: true, Default: stringdefault.StaticString("accept"),
				Description: "Action for matching traffic: `accept` or `deny`. Defaults to `accept`.",
				Validators:  []validator.String{stringvalidator.OneOf("accept", "deny")},
			},
			"protocol": rschema.StringAttribute{
				Optional: true, Computed: true,
				Description:   "IP protocol the rule matches: `tcp`, `udp`, `icmp`, or `any`.",
				Validators:    []validator.String{stringvalidator.OneOf("tcp", "udp", "icmp", "any")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"port_range": rschema.StringAttribute{
				Optional: true, Computed: true,
				Description:   "Source port or range (0-65535). For TCP and UDP rules with an explicit `destination_port_range`, omitting this argument sets the source range to `1-65535`.",
				Validators:    []validator.String{validPortRange()},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"destination_port_range": rschema.StringAttribute{
				Optional: true, Computed: true,
				Description:   "Destination port or range (0-65535), e.g. `22` for SSH, `443` for HTTPS or `8000-9000`. The API defaults this to `*` when unset.",
				Validators:    []validator.String{validPortRange()},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"source_type": rschema.StringAttribute{
				Optional: true, Computed: true, Default: stringdefault.StaticString("all"),
				Description: "How `source` is interpreted: `cidr`, `group`, `instance`, or `all`. Defaults to `all`.",
				Validators:  []validator.String{stringvalidator.OneOf("cidr", "group", "instance", "all")},
			},
			"source": rschema.StringAttribute{
				Optional: true, Computed: true,
				Description:   "Source matched by the rule; meaning depends on `source_type` (e.g. a CIDR like `203.0.113.0/24`).",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"destination_type": rschema.StringAttribute{
				Optional: true, Computed: true, Default: stringdefault.StaticString("instance"),
				Description: "How `destination` is interpreted: `cidr`, `group`, `instance`, or `all`. Defaults to `instance`.",
				Validators:  []validator.String{stringvalidator.OneOf("cidr", "group", "instance", "all")},
			},
			"destination": rschema.StringAttribute{
				Optional: true, Computed: true,
				Description:   "Destination matched by the rule; meaning depends on `destination_type`.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"ethertype": rschema.StringAttribute{
				Optional: true, Computed: true,
				Description:   "Ethernet frame type: `IPv4` or `IPv6`.",
				Validators:    []validator.String{stringvalidator.OneOf("IPv4", "IPv6")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"priority": rschema.Int64Attribute{
				Optional: true, Computed: true,
				Description:   "Rule evaluation priority; lower values are evaluated first. Must be >= 0.",
				Validators:    []validator.Int64{int64validator.AtLeast(0)},
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"enabled": rschema.BoolAttribute{
				Optional: true, Computed: true,
				Description:   "Whether the rule is active.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

const fullSourcePortRange = "1-65535"

// MTN requires a numeric portRange even for destination-only rules. Plan
// the full client range explicitly so an old source filter cannot survive
// an update and the change is visible before apply.
func (r *securityGroupRuleResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var config, plan securityGroupRuleResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || !config.PortRange.IsNull() || config.DestinationPortRange.ValueString() == "" {
		return
	}
	switch plan.Protocol.ValueString() {
	case "tcp", "udp":
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("port_range"), fullSourcePortRange)...)
	}
}

func (r *securityGroupRuleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan securityGroupRuleResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	setRuleDefaults(&plan)
	sgID, err := strconv.ParseInt(plan.SecurityGroupID.ValueString(), 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Security Group ID", err.Error())
		return
	}
	rule, err := r.client.CreateSecurityGroupRule(ctx, sgID, ruleInput(plan))
	if err != nil {
		opError(&resp.Diagnostics, "Create", "Security Group Rule", err)
		return
	}
	setRuleState(&plan, rule)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *securityGroupRuleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state securityGroupRuleResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	sgID, ruleID, err := parseRuleIDs(state)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Security Group Rule ID", err.Error())
		return
	}
	rule, err := r.client.GetSecurityGroupRule(ctx, sgID, ruleID)
	if handleReadError(ctx, err, "Security Group Rule", &resp.State, &resp.Diagnostics) {
		return
	}
	setRuleState(&state, rule)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *securityGroupRuleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan securityGroupRuleResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	setRuleDefaults(&plan)
	sgID, ruleID, err := parseRuleIDs(plan)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Security Group Rule ID", err.Error())
		return
	}
	rule, err := r.client.UpdateSecurityGroupRule(ctx, sgID, ruleID, ruleInput(plan))
	if err != nil {
		opError(&resp.Diagnostics, "Update", "Security Group Rule", err)
		return
	}
	if plan.PortRange.ValueString() == fullSourcePortRange && plan.DestinationPortRange.ValueString() != "" {
		// A PUT response may omit fields. Check the persisted rule before
		// reporting success, especially when widening the source range.
		rule, err = r.client.GetSecurityGroupRule(ctx, sgID, ruleID)
		if err != nil {
			opError(&resp.Diagnostics, "Verify", "Security Group Rule", err)
			return
		}
		if rule.PortRange != fullSourcePortRange || rule.DestinationPortRange != plan.DestinationPortRange.ValueString() {
			resp.Diagnostics.AddError("Security group rule ports not confirmed",
				fmt.Sprintf("MTN Cloud reports source port %q and destination port %q on rule %d. Review the rule before retrying.", rule.PortRange, rule.DestinationPortRange, ruleID))
			return
		}
	}
	setRuleState(&plan, rule)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *securityGroupRuleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state securityGroupRuleResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	sgID, ruleID, err := parseRuleIDs(state)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Security Group Rule ID", err.Error())
		return
	}
	if err := r.client.DeleteSecurityGroupRule(ctx, sgID, ruleID); err != nil && !client.IsNotFound(err) {
		opError(&resp.Diagnostics, "Delete", "Security Group Rule", err)
	}
}

func (r *securityGroupRuleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	sgID, ruleID, err := client.ParseRuleImportID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("security_group_id"), strconv.FormatInt(sgID, 10))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), strconv.FormatInt(ruleID, 10))...)
}

func parseRuleIDs(data securityGroupRuleResourceModel) (int64, int64, error) {
	sgID, err := strconv.ParseInt(data.SecurityGroupID.ValueString(), 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid security_group_id: %w", err)
	}
	ruleID, err := strconv.ParseInt(data.ID.ValueString(), 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid id: %w", err)
	}
	return sgID, ruleID, nil
}

func setRuleDefaults(data *securityGroupRuleResourceModel) {
	if data.Direction.IsNull() || data.Direction.IsUnknown() {
		data.Direction = types.StringValue("ingress")
	}
	if data.Policy.IsNull() || data.Policy.IsUnknown() {
		data.Policy = types.StringValue("accept")
	}
	if data.SourceType.IsNull() || data.SourceType.IsUnknown() {
		data.SourceType = types.StringValue("all")
	}
	if data.DestinationType.IsNull() || data.DestinationType.IsUnknown() {
		data.DestinationType = types.StringValue("instance")
	}
}

func ruleInput(data securityGroupRuleResourceModel) client.SecurityGroupRuleInput {
	return client.SecurityGroupRuleInput{
		Name:                 data.Name.ValueString(),
		Direction:            data.Direction.ValueString(),
		Policy:               data.Policy.ValueString(),
		Protocol:             data.Protocol.ValueString(),
		PortRange:            data.PortRange.ValueString(),
		DestinationPortRange: data.DestinationPortRange.ValueString(),
		SourceType:           data.SourceType.ValueString(),
		Source:               data.Source.ValueString(),
		DestinationType:      data.DestinationType.ValueString(),
		Destination:          data.Destination.ValueString(),
		Ethertype:            data.Ethertype.ValueString(),
		Priority:             int64Ptr(data.Priority),
		Enabled:              boolPtr(data.Enabled),
	}
}

func setRuleState(data *securityGroupRuleResourceModel, rule *client.SecurityGroupRule) {
	// These attributes are Optional+Computed: the API may normalize them (e.g.
	// default destination_port_range to "*") or omit them from its response
	// (e.g. ethertype). For omitted values keep the configured/prior value so we
	// never produce a state that differs from the plan or churns on every apply.
	data.ID = types.StringValue(strconv.FormatInt(rule.ID, 10))
	data.Name = mergeAPIString(data.Name, rule.Name)
	data.Direction = types.StringValue(rule.Direction)
	data.Policy = types.StringValue(rule.Policy)
	data.Protocol = mergeAPIString(data.Protocol, rule.Protocol)
	data.PortRange = mergeAPIString(data.PortRange, rule.PortRange)
	data.DestinationPortRange = mergeAPIString(data.DestinationPortRange, rule.DestinationPortRange)
	data.SourceType = types.StringValue(rule.SourceType)
	data.Source = mergeAPIString(data.Source, rule.Source)
	data.DestinationType = types.StringValue(rule.DestinationType)
	data.Destination = mergeAPIString(data.Destination, rule.Destination)
	data.Ethertype = mergeAPIString(data.Ethertype, rule.Ethertype)
	data.Priority = mergeAPIInt64(data.Priority, rule.Priority)
	data.Enabled = mergeAPIBool(data.Enabled, rule.Enabled)
}

func pathRootID() path.Path {
	return path.Root("id")
}
