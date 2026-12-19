package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type instanceExposureDataSource struct{ dataSourceBase }

func NewInstanceExposureDataSource() datasource.DataSource { return &instanceExposureDataSource{} }

func (*instanceExposureDataSource) Metadata(_ context.Context, r datasource.MetadataRequest, s *datasource.MetadataResponse) {
	s.TypeName = r.ProviderTypeName + "_instance_exposure"
}

func exposurePermits(desc string) schema.SetNestedAttribute {
	return schema.SetNestedAttribute{
		Optional: true, Description: desc + " Omit to approve no flows in this direction.",
		Validators: []validator.Set{setvalidator.NoNullValues()},
		NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
			"protocol": schema.StringAttribute{Required: true, Description: "tcp, udp, icmp or any. The CIDR determines the address family.", Validators: []validator.String{stringvalidator.OneOf("tcp", "udp", "icmp", "any")}},
			"cidr":     schema.StringAttribute{Required: true, Description: "Canonical remote IPv4 or IPv6 prefix.", Validators: []validator.String{validCIDR()}},
			"ports":    schema.StringAttribute{Optional: true, Description: "Single destination port or inclusive range within 1-65535. Required for TCP and UDP. Omit for ICMP or any.", Validators: []validator.String{validPortRange()}},
		}},
	}
}

func exposureFields() catalogSchema {
	return catalogSchema{
		"group_id":  catalogNumber("Attached security group ID."),
		"rule_id":   catalogNumber("Console rule ID within this group."),
		"direction": catalogText("Ingress or egress for a classified permit."),
		"protocol":  catalogText("Normalized protocol for a classified permit."),
		"cidr":      catalogText("Remote network for a classified permit."),
		"ports":     catalogText("Destination ports for a classified TCP or UDP rule."),
		"result":    catalogText("permitted, unexpected, disabled or unresolved."),
	}
}

func (*instanceExposureDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	id := func(description string) schema.Int64Attribute {
		return schema.Int64Attribute{Required: true, Description: description, Validators: []validator.Int64{int64validator.AtLeast(1)}}
	}
	resp.Schema = schema.Schema{
		Description: "Reviews one VM's visible security group configuration, including the project default. Every observed permit must fit inside one approved flow. Require complete and empty violations before promotion. Cloud rule synchronization may lag. This read does not test traffic, guest firewalls, routing or actual enforcement.",
		Attributes: map[string]schema.Attribute{
			"instance_id":        id("Existing VM to inspect."),
			"project_id":         id("Expected numeric project ID. A mismatch fails the read."),
			"forbid_public_ip":   schema.BoolAttribute{Optional: true, Description: "Report a public attachment as a violation. Defaults to false. Address evidence is always checked."},
			"permitted_ingress":  exposurePermits("Approved source networks and destination ports."),
			"permitted_egress":   exposurePermits("Approved destination networks and destination ports."),
			"group_ids":          schema.ListAttribute{Computed: true, ElementType: types.Int64Type, Description: "All observed attached group IDs, including defaults."},
			"default_group_id":   catalogNumber("Project default group ID, when uniquely resolved."),
			"has_public_ip":      catalogBool("A public attachment or globally scoped address was observed. A false value requires complete evidence to be useful."),
			"firewall_enabled":   catalogBool("Firewall flag on the instance membership response. Null if unavailable."),
			"rules":              catalogList(exposureFields(), "Visible rules ordered by group and rule ID."),
			"unexpected_permits": catalogList(exposureFields(), "Observed permits broader than the approved flows."),
			"violations":         schema.ListAttribute{Computed: true, ElementType: types.StringType, Description: "Unexpected permits, disabled firewall or a forbidden public IP."},
			"unresolved":         schema.ListAttribute{Computed: true, ElementType: types.StringType, Description: "Evidence gaps including missing groups, unsynchronized rules and unsupported peer groups."},
			"complete":           catalogBool("Whether all visible configuration could be classified. Check violations separately."),
		},
	}
}

func (d *instanceExposureDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var id, project types.Int64
	var forbid types.Bool
	get := func(k string, x any) { resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(k), x)...) }
	get("instance_id", &id)
	get("project_id", &project)
	get("forbid_public_ip", &forbid)
	var permits []client.ExposurePermit
	for _, direction := range []string{"ingress", "egress"} {
		var flows types.Set
		get("permitted_"+direction, &flows)
		if flows.IsNull() {
			continue
		}
		var rows []struct {
			CIDR     string       `tfsdk:"cidr"`
			Protocol string       `tfsdk:"protocol"`
			Ports    types.String `tfsdk:"ports"`
		}
		resp.Diagnostics.Append(flows.ElementsAs(ctx, &rows, false)...)
		for _, row := range rows {
			permits = append(permits, client.ExposurePermit{Direction: direction, CIDR: row.CIDR, Protocol: row.Protocol, Ports: row.Ports.ValueString()})
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := d.client.ReviewInstanceExposure(ctx, id.ValueInt64(), project.ValueInt64(), forbid.ValueBool(), permits)
	if err != nil {
		opError(&resp.Diagnostics, "Read", "Instance Exposure", err)
		return
	}
	resp.State.Raw = req.Config.Raw
	set := func(k string, x any) { resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(k), x)...) }
	set("group_ids", append([]int64{}, v.GroupIDs...))
	set("default_group_id", int64ValueOrNull(v.DefaultGroupID))
	set("has_public_ip", v.HasPublicIP)
	enabled := types.BoolNull()
	if v.FirewallEnabled != nil {
		enabled = types.BoolValue(bool(*v.FirewallEnabled))
	}
	set("firewall_enabled", enabled)
	set("complete", len(v.Unresolved) == 0)
	set("unresolved", append([]string{}, v.Unresolved...))
	set("violations", append([]string{}, v.Violations...))
	var rules, unexpected []catalogRow
	for _, r := range v.Rules {
		row := catalogRow{"group_id": types.Int64Value(r.GroupID), "rule_id": types.Int64Value(r.RuleID), "result": types.StringValue(r.Result),
			"protocol": optionalString(r.Protocol), "direction": optionalString(r.Direction), "cidr": optionalString(r.CIDR), "ports": optionalString(r.Ports)}
		rules = append(rules, row)
		if r.Result == "unexpected" {
			unexpected = append(unexpected, row)
		}
	}
	setCatalogList(ctx, resp, "rules", exposureFields(), rules)
	setCatalogList(ctx, resp, "unexpected_permits", exposureFields(), unexpected)
}
