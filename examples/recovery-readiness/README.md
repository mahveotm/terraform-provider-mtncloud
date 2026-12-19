# Check application recovery objectives

An independent verifier must sign both records for the same VM, disks,
backup series and fresh review challenge. Pin its public key separately.
See the [record format](../../docs/guides/snapshot-recovery.md#record-format).
Run a fresh plan before promotion. This review never creates a backup,
performs a restore or prevents VM deletion.

## Run a read-only review

Use Terraform 1.11+ and a dedicated principal with read access to the authenticated identity, VM with embedded disk inventory and restores.
Set `MTN_CLOUD_TOKEN_FILE` to a protected token file. Verify the console
endpoint and supply the expected tenant ID independently of the token.

Adapt these illustrative values in a private file outside the repository.
Before v0.7.0 is published, use the [development checkout instructions](../../contributing/development.md#validate-review-examples-before-release)
to validate and plan with the local provider. Replace the example directory
in both commands with `examples/recovery-readiness`.

```hcl
tenant_id   = 1001
instance_id = 1002
objectives = {
  max_rpo_minutes    = 15
  max_rto_minutes    = 60
  max_drill_age_days = 90
}
evidence = {
  backup_id  = 2001
  review_id  = "replace_with_fresh_challenge"
  public_key = "replace_with_pinned_verifier_key"
  backup_file = "/secure/backup.jws"
  drill_file  = "/secure/drill.jws"
}
```

With v0.7.0 or later available from the Registry, run from this directory.

```sh
terraform init
terraform plan -input=false -var-file=/secure/review.tfvars
```

A passing plan reports drill data loss and recovery time in minutes.
Expired evidence, incomplete coverage and missed objectives block the plan.
To exercise a failure, set the recovery time limit below the measured drill
duration on a test copy.

## Cleanup

No MTN resources are created. Use an isolated working copy. Restrict access
to state, inputs and plan output because they can contain tenant details.
Remove the temporary copy and local review artifacts after the check.
