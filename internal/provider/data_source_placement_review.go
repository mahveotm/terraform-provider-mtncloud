package provider

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type placementReviewDataSource struct{ dataSourceBase }

func NewPlacementReviewDataSource() datasource.DataSource { return &placementReviewDataSource{} }

func (d *placementReviewDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_placement_review"
}

func (d *placementReviewDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	text := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{Computed: true, Description: desc}
	}
	number := func(desc string) schema.Int64Attribute {
		return schema.Int64Attribute{Computed: true, Description: desc}
	}
	resp.Schema = schema.Schema{
		Description: "Checks visible instances, networks and registered storage origins against the provider's placement policy, including objects managed outside Terraform. Reads tenant-wide inventories and individual details. Unscoped objects and unmapped storage origins are reported even if they may be outside the selected projects. The result describes logical placement and cannot establish physical residency, replica locations or the caller's visibility of hidden resources.",
		Attributes: map[string]schema.Attribute{
			"project_ids": schema.SetAttribute{
				Required: true, ElementType: types.Int64Type,
				Description: "Numeric project IDs to review.",
				Validators:  []validator.Set{setvalidator.SizeAtLeast(1), setvalidator.NoNullValues(), setvalidator.ValueInt64sAre(int64validator.AtLeast(1))},
			},
			"tenant_id":     number("Tenant ID checked against the authenticated account."),
			"policy_sha256": text("SHA-256 digest of the approved placement policy."),
			"expires_at":    text("Policy expiration time in UTC (RFC 3339)."),
			"complete":      schema.BoolAttribute{Computed: true, Description: "Whether all visible objects in scope could be assessed. Also require an empty exceptions list to reject known policy violations."},
			"exceptions":    schema.ListAttribute{Computed: true, ElementType: types.StringType, Description: "Each unapproved or unverified observation in kind:id:reason format. An incomplete or unreadable inventory fails the read."},
			"observations": schema.ListNestedAttribute{
				Computed: true, Description: "Reviewed projects, networks, instances and storage registrations, ordered by category and ID.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"kind":           text("Object category. One of project, network, instance or storage_bucket."),
					"id":             number("Numeric object ID."),
					"project_id":     number("Project ID where known. For storage, the policy maps the origin to the project."),
					"group_id":       number("Observed group ID where known."),
					"cloud_id":       number("Observed cloud ID where known."),
					"network_ids":    schema.ListAttribute{Computed: true, ElementType: types.Int64Type, Description: "Observed instance network IDs in ascending order."},
					"storage_origin": text("Matched storage origin. Unapproved or malformed endpoint values are withheld."),
					"status":         text("Assessment result. One of covered, unapproved or unverified."),
					"reason":         text("Reason code for a policy exception or gap in evidence."),
					"owner":          text("Owner from the matching policy entry."),
					"approval_id":    text("Approval ID from the matching policy entry."),
					"evidence_ref":   text("External evidence reference supplied by the policy owner."),
				}},
			},
		},
	}
}

func (d *placementReviewDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var projects types.Set
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("project_ids"), &projects)...)
	var ids []int64
	resp.Diagnostics.Append(projects.ElementsAs(ctx, &ids, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	review, err := d.client.ReviewPlacements(ctx, ids)
	if err != nil {
		opError(&resp.Diagnostics, "Read", "Placement Review", err)
		return
	}
	type observation struct {
		Kind          string       `tfsdk:"kind"`
		ID            int64        `tfsdk:"id"`
		ProjectID     types.Int64  `tfsdk:"project_id"`
		GroupID       types.Int64  `tfsdk:"group_id"`
		CloudID       types.Int64  `tfsdk:"cloud_id"`
		NetworkIDs    []int64      `tfsdk:"network_ids"`
		StorageOrigin types.String `tfsdk:"storage_origin"`
		Status        string       `tfsdk:"status"`
		Reason        types.String `tfsdk:"reason"`
		Owner         types.String `tfsdk:"owner"`
		ApprovalID    types.String `tfsdk:"approval_id"`
		EvidenceRef   types.String `tfsdk:"evidence_ref"`
	}
	rows := make([]observation, 0, len(review.Observations))
	for _, o := range review.Observations {
		rows = append(rows, observation{
			Kind: o.Kind, ID: o.ID, Status: o.Status, Reason: optionalString(o.Reason),
			ProjectID: int64ValueOrNull(o.ProjectID), GroupID: int64ValueOrNull(o.GroupID), CloudID: int64ValueOrNull(o.CloudID),
			NetworkIDs: append([]int64{}, o.NetworkIDs...), StorageOrigin: optionalString(o.StorageOrigin),
			Owner: optionalString(o.Owner), ApprovalID: optionalString(o.ApprovalID), EvidenceRef: optionalString(o.EvidenceRef),
		})
	}
	resp.State.Raw = req.Config.Raw
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("tenant_id"), review.TenantID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("policy_sha256"), review.Digest)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("expires_at"), review.ExpiresAt.UTC().Format(time.RFC3339Nano))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("complete"), review.Complete)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("exceptions"), review.Exceptions)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("observations"), rows)...)
}
