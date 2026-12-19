package provider

import (
	"context"
	"regexp"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type recoveryReadinessDataSource struct{ dataSourceBase }

func NewRecoveryReadinessDataSource() datasource.DataSource { return &recoveryReadinessDataSource{} }

func (d *recoveryReadinessDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_recovery_readiness"
}

func (d *recoveryReadinessDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	number := func(desc string, rule validator.Int64) schema.Int64Attribute {
		return schema.Int64Attribute{Required: true, Description: desc, Validators: []validator.Int64{rule}}
	}
	input := func(desc string, rule validator.String) schema.StringAttribute {
		return schema.StringAttribute{Required: true, Description: desc, Validators: []validator.String{rule}}
	}
	text := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{Computed: true, Description: desc}
	}
	minutes := func(desc string) schema.Int64Attribute {
		return schema.Int64Attribute{Computed: true, Description: desc + " Rounded up to whole minutes."}
	}
	file := stringvalidator.RegexMatches(regexp.MustCompile(`\S`), "must be a nonempty file path")
	resp.Schema = schema.Schema{
		Description: "Checks externally signed backup and recovery drill evidence against the live MTN VM, its volumes and the configured recovery objectives. This read-only check does not restore resources or prevent deletion.",
		Attributes: map[string]schema.Attribute{
			"instance_id":        number("ID of the live VM to review.", int64validator.AtLeast(1)),
			"backup_id":          number("Stable numeric ID of the external backup series shared by both records.", int64validator.AtLeast(1)),
			"max_rpo_minutes":    number("Maximum age of the current recovery point and maximum data loss observed in the drill, in minutes (1 to 5256000).", int64validator.Between(1, 5256000)),
			"max_rto_minutes":    number("Maximum recovery time allowed in the drill, in minutes (1 to 5256000).", int64validator.Between(1, 5256000)),
			"max_drill_age_days": number("Maximum age of the validated drill in days (1 to 3650).", int64validator.Between(1, 3650)),
			"review_id": input("Unique CI challenge included in both signed records. Use 16 to 128 ASCII letters, digits, underscores or hyphens.",
				stringvalidator.RegexMatches(regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`), "must contain 16 to 128 ASCII letters, digits, underscores or hyphens")),
			"evidence_public_key": input("Independently pinned Ed25519 verifier public key encoded as 43 unpadded base64url characters.",
				stringvalidator.RegexMatches(regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`), "must encode a 32-byte Ed25519 public key in unpadded base64url")),
			"backup_record_file":   input("Path to the external verifier's compact JWS backup record.", file),
			"drill_record_file":    input("Path to the external verifier's compact JWS recovery drill record.", file),
			"ready":                schema.BoolAttribute{Computed: true, Description: "True when the evidence is complete and all recovery objectives are met."},
			"complete":             schema.BoolAttribute{Computed: true, Description: "Whether the required evidence could be verified. Check ready to enforce the recovery objectives."},
			"backup_age_minutes":   minutes("Age of the current recovery point."),
			"observed_rpo_minutes": minutes("Data loss measured during the drill."),
			"observed_rto_minutes": minutes("Recovery time measured during the drill."),
			"backup_consistent_at": text("UTC timestamp of the consistent recovery point in RFC 3339 format."),
			"drill_validated_at":   text("UTC timestamp of drill validation in RFC 3339 format."),
			"violations":           schema.ListAttribute{Computed: true, ElementType: types.StringType, Description: "Reason codes for recovery policy violations."},
			"unresolved":           schema.ListAttribute{Computed: true, ElementType: types.StringType, Description: "Reason codes for gaps in the evidence."},
			"evidence_source":      text("Always signed_external. An external verifier supplies the signed records."),
			"evidence_sha256":      text("SHA-256 of the two lowercase hexadecimal JWS digests joined by a period, backup first. Excludes live inventory and time limits."),
		},
	}
}

func (d *recoveryReadinessDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var p client.RecoveryReadinessPolicy
	get := func(key string, value any) {
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(key), value)...)
	}
	get("instance_id", &p.InstanceID)
	get("backup_id", &p.BackupID)
	get("max_rpo_minutes", &p.MaxRPOMinutes)
	get("max_rto_minutes", &p.MaxRTOMinutes)
	get("max_drill_age_days", &p.MaxDrillAgeDays)
	get("review_id", &p.ReviewID)
	get("evidence_public_key", &p.EvidencePublicKey)
	get("backup_record_file", &p.BackupRecordFile)
	get("drill_record_file", &p.DrillRecordFile)
	if resp.Diagnostics.HasError() {
		return
	}
	review, err := d.client.ReviewRecoveryReadiness(ctx, p)
	if err != nil {
		opError(&resp.Diagnostics, "Read", "Recovery Readiness", err)
		return
	}
	timestamp := func(t time.Time) types.String {
		if t.IsZero() {
			return types.StringNull()
		}
		return types.StringValue(t.UTC().Format(time.RFC3339Nano))
	}
	resp.State.Raw = req.Config.Raw
	set := func(key string, value any) {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(key), value)...)
	}
	set("ready", review.Ready)
	set("complete", review.Complete)
	set("backup_age_minutes", review.BackupAgeMinutes)
	set("observed_rpo_minutes", review.ObservedRPOMinutes)
	set("observed_rto_minutes", review.ObservedRTOMinutes)
	set("backup_consistent_at", timestamp(review.BackupConsistentAt))
	set("drill_validated_at", timestamp(review.DrillValidatedAt))
	set("violations", append([]string{}, review.Violations...))
	set("unresolved", append([]string{}, review.Unresolved...))
	set("evidence_source", "signed_external")
	set("evidence_sha256", review.EvidenceSHA256)
}
