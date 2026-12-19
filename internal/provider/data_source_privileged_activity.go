package provider

import (
	"context"
	"regexp"
	"slices"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type privilegedActivityDataSource struct{ dataSourceBase }

func NewPrivilegedActivityDataSource() datasource.DataSource { return &privilegedActivityDataSource{} }

func (d *privilegedActivityDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_privileged_activity"
}

func (d *privilegedActivityDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	text := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{Computed: true, Description: desc}
	}
	list := func(desc string) schema.ListAttribute {
		return schema.ListAttribute{Computed: true, ElementType: types.StringType, Description: desc}
	}
	uuid := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	resp.Schema = schema.Schema{
		Description: "Reviews all visible activity in a closed interval for privileged access investigations. Use a tenant-scoped principal. The API does not identify each event's tenant or the actor's historical privileges. This feed cannot prove audit retention or coverage of hidden activity. Names, messages and raw payloads are withheld.",
		Attributes: map[string]schema.Attribute{
			"tenant_id": schema.Int64Attribute{Required: true, Validators: []validator.Int64{int64validator.AtLeast(1)}, Description: "Expected tenant ID checked against the caller's authenticated account."},
			"start":     schema.StringAttribute{Required: true, Description: "Inclusive RFC 3339 interval start."},
			"end":       schema.StringAttribute{Required: true, Description: "Inclusive RFC 3339 interval end, after start and no later than now."},
			"approved_event_ids": schema.SetAttribute{
				Optional: true, ElementType: types.StringType,
				Validators:  []validator.Set{setvalidator.NoNullValues(), setvalidator.ValueStringsAre(stringvalidator.RegexMatches(uuid, "must be a lowercase UUID"))},
				Description: "Event UUIDs approved externally for this interval. Omit to disable reconciliation. An empty set approves no events.",
			},
			"coverage":             text("Always visible_activity. Only events visible to the authenticated principal are assessed."),
			"complete":             schema.BoolAttribute{Computed: true, Description: "Whether visible activity could be assessed without detected gaps. Check both reconciliation lists separately when using approved_event_ids."},
			"unresolved":           list("Sorted reason codes for incomplete evidence, including unavailable actor or object details, unsupported categories, paging anomalies and the 1,000 event or 20 page safety limits."),
			"evidence_sha256":      text("SHA-256 digest of tenant ID, UTC interval, sanitized events and unresolved reasons. Excludes approvals."),
			"unapproved_event_ids": list("Observed event UUIDs absent from the configured approvals, or empty if reconciliation is disabled."),
			"missing_event_ids":    list("Approved event UUIDs missing from the observed events. Incomplete coverage can cause missing events."),
			"events": schema.ListNestedAttribute{
				Computed: true, Description: "Visible events sorted by timestamp and UUID. Entries with invalid IDs or timestamps, duplicates and out-of-window entries are excluded and reported in unresolved.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"id":            text("Event UUID."),
					"timestamp":     text("UTC timestamp in RFC 3339 format."),
					"activity_type": text("Recognized category (Admin, Alert or Provisioning), otherwise null."),
					"actor_id":      schema.Int64Attribute{Computed: true, Description: "Numeric actor ID, if available."},
					"object_type":   text("Recognized object type (ComputeServer, Instance, MonitorCheck, User or UserGroup), otherwise null."),
					"object_id":     schema.Int64Attribute{Computed: true, Description: "Numeric object ID for a recognized object type, if available."},
					"success":       schema.BoolAttribute{Computed: true, Description: "Reported success, if available."},
				}},
			},
		},
	}
}

func (d *privilegedActivityDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var tenantID int64
	var start, end string
	var approved types.Set
	get := func(key string, value any) {
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(key), value)...)
	}
	get("tenant_id", &tenantID)
	get("start", &start)
	get("end", &end)
	get("approved_event_ids", &approved)
	var ids []string
	if !approved.IsNull() {
		resp.Diagnostics.Append(approved.ElementsAs(ctx, &ids, false)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	review, err := d.client.ReviewActivity(ctx, tenantID, start, end)
	if err != nil {
		opError(&resp.Diagnostics, "Read", "Privileged Activity", err)
		return
	}
	type event struct {
		ID           string       `tfsdk:"id"`
		Timestamp    string       `tfsdk:"timestamp"`
		ActivityType types.String `tfsdk:"activity_type"`
		ActorID      types.Int64  `tfsdk:"actor_id"`
		ObjectType   types.String `tfsdk:"object_type"`
		ObjectID     types.Int64  `tfsdk:"object_id"`
		Success      types.Bool   `tfsdk:"success"`
	}
	missing := map[string]bool{}
	for _, id := range ids {
		missing[id] = true
	}
	rows := make([]event, 0, len(review.Events))
	unapproved := []string{}
	for _, e := range review.Events {
		rows = append(rows, event{
			ID: e.ID, Timestamp: e.Timestamp.Format(time.RFC3339Nano), ActivityType: optionalString(e.ActivityType),
			ActorID: int64ValueOrNull(e.ActorID), ObjectType: optionalString(e.ObjectType), ObjectID: int64ValueOrNull(e.ObjectID),
			Success: types.BoolPointerValue(e.Success),
		})
		if !approved.IsNull() && !missing[e.ID] {
			unapproved = append(unapproved, e.ID)
		}
		delete(missing, e.ID)
	}
	absent := []string{}
	for id := range missing {
		absent = append(absent, id)
	}
	slices.Sort(absent)
	slices.Sort(unapproved)
	resp.State.Raw = req.Config.Raw
	set := func(key string, value any) {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(key), value)...)
	}
	set("coverage", "visible_activity")
	set("complete", len(review.Unresolved) == 0)
	set("unresolved", review.Unresolved)
	set("evidence_sha256", review.EvidenceSHA256)
	set("events", rows)
	set("unapproved_event_ids", unapproved)
	set("missing_event_ids", absent)
}
