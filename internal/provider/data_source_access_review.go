package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type accessReviewDataSource struct{ dataSourceBase }

func NewAccessReviewDataSource() datasource.DataSource { return &accessReviewDataSource{} }

func (d *accessReviewDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_access_review"
}

func (d *accessReviewDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	id := func(desc string) schema.Int64Attribute {
		return schema.Int64Attribute{Required: true, Description: desc, Validators: []validator.Int64{int64validator.AtLeast(1)}}
	}
	grant := schema.SingleNestedAttribute{
		Required: true, Description: "A feature code and exact access level reported by MTN.",
		Attributes: map[string]schema.Attribute{
			"code":   schema.StringAttribute{Required: true, Description: "Case-sensitive feature code."},
			"access": schema.StringAttribute{Required: true, Description: "Case-sensitive access level, such as full."},
		},
	}
	resp.Schema = schema.Schema{
		Description: "Reviews separation of duties for every visible tenant user, including disabled users and assignments made outside Terraform. Checks role assignments and optionally the effective feature grants returned by MTN. Visibility is limited to the caller. Supply an independent roster to detect missing users.",
		Attributes: map[string]schema.Attribute{
			"tenant_id": id("Tenant ID to verify against the authenticated account and each user."),
			"incompatible_role_pairs": schema.SetNestedAttribute{
				Optional: true, Description: "Pairs of distinct role IDs that no single user should hold together.",
				Validators: []validator.Set{setvalidator.NoNullValues()},
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"role_a": id("First role ID."), "role_b": id("Second role ID."),
				}},
			},
			"require_effective_permissions": schema.BoolAttribute{Optional: true, Description: "Require effective feature evidence for each user. Defaults to false. Feature pairs always require this evidence."},
			"forbidden_feature_pairs": schema.SetNestedAttribute{
				Optional: true, Description: "Pairs of effective feature grants that must not coexist. Each pair checks two distinct codes at exact access levels. Missing codes leave the review incomplete.",
				Validators:   []validator.Set{setvalidator.NoNullValues()},
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{"first": grant, "second": grant}},
			},
			"expected_user_ids": schema.SetAttribute{
				Optional: true, ElementType: types.Int64Type, Description: "Independent roster of users who must be visible. Additional visible users are always reviewed.",
				Validators: []validator.Set{setvalidator.SizeAtLeast(1), setvalidator.NoNullValues(), setvalidator.ValueInt64sAre(int64validator.AtLeast(1))},
			},
			"users": schema.ListNestedAttribute{
				Computed: true, Description: "Visible users ordered by numeric ID. Unavailable fields are null.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"user_id":        schema.Int64Attribute{Computed: true, Description: "User ID."},
					"enabled":        schema.BoolAttribute{Computed: true, Description: "Whether this account is enabled."},
					"role_ids":       schema.ListAttribute{Computed: true, ElementType: types.Int64Type, Description: "Assigned role IDs in ascending order."},
					"feature_access": schema.MapAttribute{Computed: true, ElementType: types.StringType, Description: "Observed effective access levels for feature codes selected by the configured pairs."},
				}},
			},
			"role_ids":        schema.ListAttribute{Computed: true, ElementType: types.Int64Type, Description: "All visible role IDs in ascending order, including unassigned roles."},
			"coverage":        schema.StringAttribute{Computed: true, Description: "Scope of the check, either visible_users or expected_and_visible_users. Neither can rule out hidden users absent from the supplied roster."},
			"complete":        schema.BoolAttribute{Computed: true, Description: "True when all required evidence was available. Also require an empty conflicts list to enforce separation of duties."},
			"conflicts":       schema.ListAttribute{Computed: true, ElementType: types.StringType, Description: "Detected user:id:incompatible_roles:role_a:role_b and user:id:forbidden_features:code=access:code=access violations."},
			"unresolved":      schema.ListAttribute{Computed: true, ElementType: types.StringType, Description: "Stable reason codes for missing users, roles or evidence. Unreadable or inconsistent inventories fail the read."},
			"evidence_sha256": schema.StringAttribute{Computed: true, Description: "SHA-256 digest of the tenant, normalized policy, observed assignments, selected grants and findings."},
		},
	}
}

func (d *accessReviewDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var policy client.AccessReviewPolicy
	var pairs []struct {
		A int64 `tfsdk:"role_a"`
		B int64 `tfsdk:"role_b"`
	}
	type grant struct {
		Code   string `tfsdk:"code"`
		Access string `tfsdk:"access"`
	}
	var features []struct {
		First  grant `tfsdk:"first"`
		Second grant `tfsdk:"second"`
	}
	var require types.Bool
	get := func(key string, value any) {
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(key), value)...)
	}
	get("tenant_id", &policy.TenantID)
	get("incompatible_role_pairs", &pairs)
	get("forbidden_feature_pairs", &features)
	get("require_effective_permissions", &require)
	get("expected_user_ids", &policy.ExpectedUserIDs)
	if resp.Diagnostics.HasError() {
		return
	}
	policy.RequireEffectivePermissions = require.ValueBool()
	for _, pair := range pairs {
		policy.IncompatibleRolePairs = append(policy.IncompatibleRolePairs, [2]int64{pair.A, pair.B})
	}
	for _, pair := range features {
		policy.ForbiddenFeaturePairs = append(policy.ForbiddenFeaturePairs, [2]client.FeatureGrant{client.FeatureGrant(pair.First), client.FeatureGrant(pair.Second)})
	}
	r, err := d.client.ReviewAccess(ctx, policy)
	if err != nil {
		opError(&resp.Diagnostics, "Read", "Access Review", err)
		return
	}
	type user struct {
		ID            int64             `tfsdk:"user_id"`
		Enabled       *bool             `tfsdk:"enabled"`
		RoleIDs       []int64           `tfsdk:"role_ids"`
		FeatureAccess map[string]string `tfsdk:"feature_access"`
	}
	rows := make([]user, 0, len(r.Users))
	for _, u := range r.Users {
		rows = append(rows, user{u.UserID, u.Enabled, u.RoleIDs, u.FeatureAccess})
	}
	resp.State.Raw = req.Config.Raw
	set := func(key string, value any) {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(key), value)...)
	}
	set("users", rows)
	set("role_ids", r.RoleIDs)
	set("coverage", r.Coverage)
	set("complete", r.Complete)
	set("conflicts", r.Conflicts)
	set("unresolved", r.Unresolved)
	set("evidence_sha256", r.EvidenceSHA256)
}
