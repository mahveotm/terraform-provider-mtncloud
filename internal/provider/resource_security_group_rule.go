package provider

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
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
	CloudSynced          types.Bool   `tfsdk:"cloud_synced"`
	CloudID              types.String `tfsdk:"cloud_rule_id"`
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
		Description: "Manages a rule in an MTN Cloud security group. Changing the rule replaces it.",
		Attributes: map[string]rschema.Attribute{
			"id":            rschema.StringAttribute{Computed: true, Description: "Catalog rule identity or legacy numeric rule ID."},
			"cloud_synced":  rschema.BoolAttribute{Computed: true, Description: "Whether the latest group read confirmed the cloud rule UUID. False while unconfirmed, null for legacy rules. This does not prove packet delivery."},
			"cloud_rule_id": rschema.StringAttribute{Computed: true, Description: "Cloud rule ID prefix, expanded to the UUID after MTN synchronizes the group."},
			"security_group_id": rschema.StringAttribute{
				Required:      true,
				Description:   "ID of the security group this rule belongs to. Changing it forces a new rule.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": rschema.StringAttribute{
				Optional: true, Computed: true,
				Description:   "Optional rule name. Enabled rules accept up to 200 ASCII letters, digits, spaces and `._/-` characters. Omit leading and trailing spaces.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIfConfigured()},
			},
			"direction": rschema.StringAttribute{
				Optional: true, Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Default:     stringdefault.StaticString("ingress"),
				Description: "Traffic direction the rule applies to: `ingress` or `egress`. Defaults to `ingress`.",
				Validators:  []validator.String{stringvalidator.OneOf("ingress", "egress")},
			},
			"policy": rschema.StringAttribute{
				Optional: true, Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Default:     stringdefault.StaticString("accept"),
				Description: "Defaults to `accept`, the only supported policy for new enabled rules. `deny` is available for disabled records.",
				Validators:  []validator.String{stringvalidator.OneOf("accept", "deny")},
			},
			"protocol": rschema.StringAttribute{
				Optional: true, Computed: true,
				Description:   "Required for enabled rules. Set `tcp`, `udp` or `icmp`. Only disabled records can be created with `any`.",
				Validators:    []validator.String{stringvalidator.OneOf("tcp", "udp", "icmp", "any")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIfConfigured()},
			},
			"port_range": rschema.StringAttribute{
				Optional: true, Computed: true,
				Description:   "Omit for enabled rules. For TCP and UDP with a destination port, the provider sets omitted source ports to `1-65535`.",
				Validators:    []validator.String{validPortRange()},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIfConfigured()},
			},
			"destination_port_range": rschema.StringAttribute{
				Optional: true, Computed: true,
				Description:   "Enabled TCP and UDP rules require a port or ascending range within 1–65535, such as `443` or `8000-9000`. Omit for ICMP.",
				Validators:    []validator.String{validPortRange()},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIfConfigured()},
			},
			"source_type": rschema.StringAttribute{
				Optional: true, Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Default:     stringdefault.StaticString("all"),
				Description: "Defaults to `all`, which enabled rules reject. For enabled ingress set `cidr` or `group`. For enabled egress set `instance`.",
				Validators:  []validator.String{stringvalidator.OneOf("cidr", "group", "instance", "all")},
			},
			"source": rschema.StringAttribute{
				Optional: true, Computed: true,
				Description:   "For enabled ingress, supply a canonical CIDR or the remote security group’s `external_id` UUID. Omit for enabled egress.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIfConfigured()},
			},
			"destination_type": rschema.StringAttribute{
				Optional: true, Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Default:     stringdefault.StaticString("instance"),
				Description: "Defaults to `instance` for ingress. For enabled egress set `cidr` or `group`. Only disabled records can be created with `all`.",
				Validators:  []validator.String{stringvalidator.OneOf("cidr", "group", "instance", "all")},
			},
			"destination": rschema.StringAttribute{
				Optional: true, Computed: true,
				Description:   "For enabled egress, supply a canonical CIDR or the remote security group’s `external_id` UUID. Omit for enabled ingress.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIfConfigured()},
			},
			"ethertype": rschema.StringAttribute{
				Optional: true, Computed: true,
				Description:   "Address family for the rule, `IPv4` or `IPv6`. Enabled rules infer it from the CIDR or default to `IPv4` for group references.",
				Validators:    []validator.String{stringvalidator.OneOf("IPv4", "IPv6")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIfConfigured()},
			},
			"priority": rschema.Int64Attribute{
				Optional: true, Computed: true,
				Description:   "Nonnegative priority for disabled records. Omit for enabled rules.",
				Validators:    []validator.Int64{int64validator.AtLeast(0)},
				PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplaceIfConfigured()},
			},
			"enabled": rschema.BoolAttribute{
				Optional: true, Computed: true,
				Description:   "New rules default to enabled and use the Security Groups workflow. Explicitly disabled rules are console records only.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplaceIfConfigured()},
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
	if resp.Diagnostics.HasError() {
		return
	}
	// Validate the configuration before destroying an existing rule. Optional
	// computed fields in the plan can still contain the old numeric rule values.
	if (req.State.Raw.IsNull() || len(resp.RequiresReplace) > 0 || plan.ID.IsUnknown()) && !config.Enabled.IsUnknown() && (config.Enabled.IsNull() || config.Enabled.ValueBool()) {
		if !config.Name.IsUnknown() && !config.Direction.IsUnknown() && !config.Policy.IsUnknown() && !config.Protocol.IsUnknown() &&
			!config.SourceType.IsUnknown() && !config.Source.IsUnknown() && !config.PortRange.IsUnknown() && !config.DestinationPortRange.IsUnknown() &&
			!config.DestinationType.IsUnknown() && !config.Destination.IsUnknown() && !config.Ethertype.IsUnknown() && !config.Priority.IsUnknown() {
			setRuleDefaults(&config)
			if err := client.ValidateCloudRule(ruleInput(config)); err != nil {
				resp.Diagnostics.AddError("Unsupported enabled security group rule", err.Error())
				return
			}
		}
	}
	if !config.PortRange.IsNull() || config.DestinationPortRange.ValueString() == "" {
		return
	}
	switch plan.Protocol.ValueString() {
	case "tcp", "udp":
		port := path.Root("port_range")
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, port, fullSourcePortRange)...)
		// An omitted source port can change the rule even if every
		// configured value still matches the existing rule.
		if !req.State.Raw.IsNull() {
			var prior types.String
			resp.Diagnostics.Append(req.State.GetAttribute(ctx, port, &prior)...)
			if prior.ValueString() != fullSourcePortRange {
				resp.RequiresReplace = append(resp.RequiresReplace, port)
			}
		}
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
	if plan.Enabled.IsUnknown() || plan.Enabled.IsNull() || plan.Enabled.ValueBool() {
		rule, err := r.client.AddCloudRule(ctx, sgID, ruleInput(plan))
		if rule != nil {
			setCloudState(&plan, rule)
			if err == nil {
				warnRuleSync(&resp.Diagnostics, plan)
			}
			resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		}
		if err != nil {
			opError(&resp.Diagnostics, "Create", "Security Group Rule", err)
		}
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
	if strings.HasPrefix(state.ID.ValueString(), "catalog-") {
		sg, err := strconv.ParseInt(state.SecurityGroupID.ValueString(), 10, 64)
		if err != nil {
			resp.Diagnostics.AddError("Invalid security group ID", err.Error())
			return
		}
		group, err := r.client.GetSecurityGroup(ctx, sg)
		if handleReadError(ctx, err, "Security Group", &resp.State, &resp.Diagnostics) {
			return
		}
		uuid, removed, err := group.SyncedCloudRule(state.ID.ValueString(), state.CloudID.ValueString(), ruleInput(state))
		if err != nil {
			resp.Diagnostics.AddError("Cloud security group rule mismatch", err.Error()+". Inspect the Security Groups workflow inventory before replacing or importing this rule.")
			return
		}
		if removed {
			resp.State.RemoveResource(ctx)
			return
		}
		if uuid != "" {
			state.CloudID = types.StringValue(uuid)
			state.CloudSynced = types.BoolValue(true)
			resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
			return
		}
		state.CloudSynced = types.BoolValue(false)
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		warnRuleSync(&resp.Diagnostics, state)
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
	if rule.ExternalID == "" && (rule.Enabled == nil || bool(*rule.Enabled)) {
		resp.Diagnostics.AddWarning("Unverified numeric security group rule", "MTN Cloud returned no cloud ID for this rule. Check the Security Groups workflow and test traffic. If the rule is unenforced, review a replacement with terraform plan -replace=RESOURCE_ADDRESS.")
	}
	setRuleState(&state, rule)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *securityGroupRuleResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError("Unexpected security group rule update", "Rule changes require replacement. Please report this provider error.")
}

func (r *securityGroupRuleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state securityGroupRuleResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if strings.HasPrefix(state.ID.ValueString(), "catalog-") {
		sg, err := strconv.ParseInt(state.SecurityGroupID.ValueString(), 10, 64)
		if err == nil {
			err = r.client.DeleteCloudRule(ctx, sg, state.ID.ValueString(), state.CloudID.ValueString())
		}
		if err != nil {
			opError(&resp.Diagnostics, "Delete", "Security Group Rule", err)
		}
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
	group, id, _ := strings.Cut(req.ID, ":")
	if strings.HasPrefix(id, "catalog-") {
		sg, err := strconv.ParseInt(group, 10, 64)
		if err != nil || sg <= 0 {
			resp.Diagnostics.AddError("Invalid group ID", "Expected a positive group ID.")
			return
		}
		g, err := r.client.GetSecurityGroup(ctx, sg)
		if err != nil {
			opError(&resp.Diagnostics, "Read", "Security Group", err)
			return
		}
		rule, err := r.client.LookupCloudRule(ctx, g, id, "")
		if err != nil {
			opError(&resp.Diagnostics, "Import", "Security Group Rule", err)
			return
		}
		if rule == nil {
			resp.Diagnostics.AddError("Rule not found", "No matching managed rule in the cloud group.")
			return
		}
		state := securityGroupRuleResourceModel{SecurityGroupID: types.StringValue(group)}
		setCloudState(&state, rule)
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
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
	data.CloudSynced = types.BoolNull()
	data.CloudID = types.StringNull()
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

func warnRuleSync(d *diag.Diagnostics, m securityGroupRuleResourceModel) {
	d.AddWarning("Cloud rule synchronization pending", fmt.Sprintf("Security group %s has not confirmed rule %s through the group API. Terraform retains its last settings and cannot confirm drift or packet delivery. Refresh after synchronization and verify traffic independently.", m.SecurityGroupID.ValueString(), m.ID.ValueString()))
}

func setCloudState(data *securityGroupRuleResourceModel, rule *client.CloudRule) {
	in := rule.Input
	setRuleDefaults(data)
	data.CloudSynced = types.BoolValue(false)
	data.ID = types.StringValue(rule.ID)
	data.CloudID = mergeAPIString(types.StringNull(), rule.Prefix)
	data.Name = mergeAPIString(data.Name, in.Name)
	data.Protocol = types.StringValue(in.Protocol)
	data.Direction = types.StringValue(in.Direction)
	data.PortRange = optionalString(in.PortRange)
	data.DestinationPortRange = optionalString(in.DestinationPortRange)
	data.SourceType = types.StringValue(in.SourceType)
	data.Source = optionalString(in.Source)
	data.DestinationType = types.StringValue(in.DestinationType)
	data.Destination = optionalString(in.Destination)
	data.Ethertype = types.StringValue(in.Ethertype)
	data.Enabled = types.BoolValue(true)
	data.Priority = types.Int64Null()
}
