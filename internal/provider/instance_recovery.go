package provider

import (
	"context"
	"os"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

func recoveryProtectionBlock() schema.ListNestedBlock {
	number := func(description string, rule validator.Int64) schema.Int64Attribute {
		return schema.Int64Attribute{Required: true, Description: description, Validators: []validator.Int64{rule}}
	}
	file := func(description string) schema.StringAttribute {
		return schema.StringAttribute{Required: true, Description: description, Validators: []validator.String{
			stringvalidator.RegexMatches(regexp.MustCompile(`\S`), "must be a nonempty file path"),
		}}
	}
	return schema.ListNestedBlock{
		Description: "Require signed recovery evidence before Terraform deletes or replaces this VM. Set MTN_CLOUD_RECOVERY_REVIEW_ID independently for the destructive run. Changing or removing this block requires a separate apply under the saved policy.",
		Validators:  []validator.List{listvalidator.SizeAtMost(1)},
		NestedObject: schema.NestedBlockObject{Attributes: map[string]schema.Attribute{
			"backup_id":          number("Stable ID of the external backup series for this VM.", int64validator.AtLeast(1)),
			"max_rpo_minutes":    number("Maximum backup age and observed data loss in minutes.", int64validator.Between(1, 5256000)),
			"max_rto_minutes":    number("Maximum observed restore time in minutes.", int64validator.Between(1, 5256000)),
			"max_drill_age_days": number("Maximum age of the successful restore drill in days.", int64validator.Between(1, 3650)),
			"evidence_public_key": schema.StringAttribute{Required: true, Description: "Independently pinned Ed25519 public key, encoded as unpadded base64url.", Validators: []validator.String{
				stringvalidator.RegexMatches(regexp.MustCompile(`^[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$`), "must encode a 32-byte Ed25519 public key in canonical unpadded base64url"),
			}},
			"backup_record_file": file("Path to the signed backup record on the Terraform runner."),
			"drill_record_file":  file("Path to the signed drill record on the Terraform runner."),
		}},
	}
}

// An omitted list block may be null in upgraded state or empty in a plan.
// Unknown or malformed prior protection must never allow unguarded deletion.
func (m instanceResourceModel) protected() bool {
	return m.RecoveryProtection.IsUnknown() || len(m.RecoveryProtection.Elements()) > 0
}

// Only prior state supplies the deletion policy. The runner supplies the
// challenge separately so removing configuration cannot drop protection and
// routine refreshes never need access to the receipts.
func (m instanceResourceModel) recoveryPolicy(ctx context.Context, id int64, diags *diag.Diagnostics) client.RecoveryReadinessPolicy {
	var blocks []struct {
		BackupID types.Int64  `tfsdk:"backup_id"`
		MaxRPO   types.Int64  `tfsdk:"max_rpo_minutes"`
		MaxRTO   types.Int64  `tfsdk:"max_rto_minutes"`
		MaxAge   types.Int64  `tfsdk:"max_drill_age_days"`
		Key      types.String `tfsdk:"evidence_public_key"`
		Backup   types.String `tfsdk:"backup_record_file"`
		Drill    types.String `tfsdk:"drill_record_file"`
	}
	diags.Append(m.RecoveryProtection.ElementsAs(ctx, &blocks, false)...)
	if len(blocks) != 1 || diags.HasError() {
		diags.AddError("Invalid recovery protection state", "Expected one saved recovery_protection block. Verify the protected instance state.")
		return client.RecoveryReadinessPolicy{}
	}
	b := blocks[0]
	return client.RecoveryReadinessPolicy{
		InstanceID: id, BackupID: b.BackupID.ValueInt64(),
		MaxRPOMinutes: b.MaxRPO.ValueInt64(), MaxRTOMinutes: b.MaxRTO.ValueInt64(), MaxDrillAgeDays: b.MaxAge.ValueInt64(),
		EvidencePublicKey: b.Key.ValueString(), BackupRecordFile: b.Backup.ValueString(), DrillRecordFile: b.Drill.ValueString(),
		ReviewID: os.Getenv("MTN_CLOUD_RECOVERY_REVIEW_ID"),
	}
}

func (r *instanceResource) checkRecovery(ctx context.Context, prior instanceResourceModel, diags *diag.Diagnostics) {
	id, ok := parseID(prior.ID, "Instance", diags)
	if !ok {
		return
	}
	p := prior.recoveryPolicy(ctx, id, diags)
	if diags.HasError() {
		return
	}
	ctx = r.client.WithPlacement(ctx, prior.GroupID.ValueInt64(), prior.CloudID.ValueInt64(), prior.ResourcePoolID.ValueString())
	if err := r.client.CheckInstanceRecovery(ctx, p, prior.ResourcePoolID.ValueString()); err != nil {
		diags.AddError("Instance recovery protection", err.Error())
	}
}
