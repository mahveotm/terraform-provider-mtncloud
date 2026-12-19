---
page_title: "Tutorial - Check a VM before production deployment"
description: "Run a read-only review that blocks promotion on unexpected network access or inadequate recovery evidence."
---

# Check a VM before production deployment

Use the [production readiness module](https://github.com/mahveotm/terraform-provider-mtncloud/tree/main/examples/production-readiness)
to decide whether one private VM meets your network and recovery policies.
Both checks must pass in the same fresh plan. This review creates no
infrastructure and makes no changes to the VM.

**Version requirement.** Use Terraform 1.11 or later. The review data
sources are unavailable in v0.6.4. The commands below use a reviewed
development checkout and the Go version in `go.mod`.

## 1. Establish the scope

Use a trusted runner with a [token file](getting-started.md) and verified
HTTPS. Grant read access to the authenticated identity, VM, attached disks,
restores, group memberships and firewall rules. Confirm the tenant, numeric
project and VM IDs against an independent inventory. Review the project
default group as well as the VM's other groups.

Decide which flows and recovery objectives are approved before examining
the results. In this example, the VM can accept HTTPS from one subnet and
initiate HTTPS to another. A public IP or a broader permit fails the check.
An omitted allowlist permits no flows in that direction.

## 2. Obtain fresh evidence

Generate a new challenge with `openssl rand -hex 16` on the trusted runner.
Give it to the independent verifier for this review. Have the verifier sign
the [backup and restore drill records](snapshot-recovery.md#record-format)
for the same live source VM, disk set and backup series. Pin the trusted
public key separately. Keep the signing key outside Terraform.

For a rehearsal, use the [PostgreSQL test drill](https://github.com/mahveotm/terraform-provider-mtncloud/blob/main/examples/disaster-recovery-drill/postgresql.md)
and its own fresh challenge. Keep the source VM available through the
review. Never authorize production with a test key or sample workload.
The [SQLite tutorial](backup-recovery.md) measures recovery manually and
cannot supply these records.

## 3. Configure the review

Create a private file outside the checkout, for example
`/secure/review.tfvars`, readable only by the runner. Replace every sample
value, including the challenge and the pinned public key. The key must
be the unpadded base64url representation of the 32-byte public key.

```hcl
tenant_id   = 1001
instance_id = 1002
project_id  = 101

permitted_ingress = [
  { protocol = "tcp", ports = "443", cidr = "10.20.0.0/24" }
]
permitted_egress = [
  { protocol = "tcp", ports = "443", cidr = "10.21.0.0/24" }
]
objectives = {
  max_rpo_minutes    = 15
  max_rto_minutes    = 60
  max_drill_age_days = 90
}
evidence = {
  backup_id   = 2001
  review_id   = "replace_with_fresh_challenge"
  public_key  = "replace_with_pinned_verifier_key"
  backup_file = "/secure/backup.jws"
  drill_file  = "/secure/drill.jws"
}
```

Here the latest consistent backup must be at most 15 minutes old. The
drill must have lost at most 15 minutes of data, restored service within
60 minutes and finished within the last 90 days.

## 4. Run a read-only plan

From the repository root, use an isolated copy of the module with no
previous state. The temporary CLI override is scoped to the subshell.
Skip `terraform init` with this development override. The commands delete
only the temporary build and module copy on exit.

```sh
(
  set -eu
  umask 077
  work=$(mktemp -d)
  trap 'rm -rf "$work"' EXIT
  mkdir "$work/module" "$work/bin"
  cp examples/production-readiness/main.tf "$work/module/"
  go build -o "$work/bin/terraform-provider-mtncloud" .
  export TF_CLI_CONFIG_FILE="$work/dev.tfrc"
  printf 'provider_installation {\n  dev_overrides {\n    "mahveotm/mtncloud" = "%s"\n  }\n}\n' "$work/bin" > "$TF_CLI_CONFIG_FILE"
  terraform -chdir="$work/module" validate
  terraform -chdir="$work/module" plan -input=false -var-file=/secure/review.tfvars
)
```

## 5. Make the release decision

Require a successful plan, **`ready = true`** under **Changes to Outputs**
and no managed changes. The module uses postconditions so a failed review
returns a plan error. Configure the deployment job to stop on a failed
review. Do not run `terraform apply` on this module.

| Result | Next action |
|---|---|
| Exposure check fails | Inspect [VM exposure](../data-sources/instance_exposure.md), including default rules and unresolved groups. Correct unexpected access before retrying. |
| Recovery check fails | Check [recovery readiness](../data-sources/recovery_readiness.md) for expired records, changed disks, missed objectives or a missing restore status. Obtain fresh evidence. |
| An API read or signature check fails | Stop promotion. Verify visibility, VM identity, file paths, the trusted key and the current challenge. |
| Both checks pass | Record the decision and test application connectivity independently. Recheck if configuration or evidence changes before deployment. |

For a negative test in a disposable rehearsal, remove an approved flow
that you know is present and run a new review with a fresh challenge and
records. Expect a failed plan. Restore the approved policy and repeat
the review before making any release decision.

Keep only the authorized audit record. Protect logs and remove temporary
input and evidence files according to your retention policy. The review
does not enforce VM deletion protection. See [recovery protection](../resources/instance.md#recovery-protection)
and the [limits of live verification](support.md#recovery-checks).
