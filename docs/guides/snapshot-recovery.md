---
page_title: "Backup and recovery"
description: "Schedule backups, check recovery points and submit a one-time VM rollback."
---

# Backup and recovery

| Goal | What to do |
|---|---|
| Schedule backups | [Create a job and assign sources](#check-backup-coverage) in MTN Cloud. |
| Test whether data can be recovered | [Run a restore drill](recovery.md) on an isolated target. |
| Decide whether to deploy | [Check signed recovery records](#verify-recovery-readiness) against the current VM and disks. |
| Block VM deletion or replacement | [Enable recovery protection](#protect-a-vm-from-deletion) on the managed instance. |
| Undo changes on a VM | [Check snapshot support](#check-snapshot-support) before planning an in-place rollback. |

See [recovery test results](support.md) for the scope of the
PostgreSQL drill and the checks that used simulated records.

## Check backup coverage

1. Create a [backup job](../resources/backup_job.md) with a positive
   retention count. Add an [execute schedule](../resources/execute_schedule.md)
   if you want it to run automatically.
2. Assign sources separately in MTN Cloud. Refresh the job and inspect
   `backup_ids`. An empty set means the job protects no sources. A null
   value means MTN omitted the assignment details. Investigate a scheduled
   job warning before relying on it.
3. Check `mtncloud_backup_jobs`, `mtncloud_backup_types` and `mtncloud_backups`
   to confirm the job, type and sources. Inspect `mtncloud_backup_results`
   for successful runs and `mtncloud_backup_restores` for restore history.
4. Restore a recovery point and verify the application data. A source
   assignment alone cannot establish that the data is recoverable.

**Lowering retention can expire older recovery points.** Detach sources
before deleting a job.

## Verify recovery readiness

Use the [read-only review example](https://github.com/mahveotm/terraform-provider-mtncloud/tree/main/examples/recovery-readiness)
to run a separate plan before deployment.

Set the maximum tolerable data loss (recovery point objective, RPO) and
downtime (recovery time objective, RTO). For example, a 15-minute RPO and
a 60-minute RTO allow at most 15 minutes of lost transactions and one hour
to restore and validate service.

Require `self.ready` in a postcondition on
[`mtncloud_recovery_readiness`](../data-sources/recovery_readiness.md).
The data source reads the authenticated account, VM and visible restores
over verified HTTPS. It never submits a backup, runs a restore or blocks
VM deletion. Run a fresh plan when evidence changes or expires. Applying
a saved plan can reuse a previous result.

### Protect a VM from deletion

Apply the optional
[`recovery_protection` block](../resources/instance.md)
on the managed VM. Terraform checks the saved policy again before deleting
the VM, including during replacement from a saved plan. Changing or removing
the policy requires a separate apply that satisfies the previous policy.
Set `MTN_CLOUD_RECOVERY_REVIEW_ID` to the verifier's fresh challenge for
both plan and apply. This protection does not cover automatic expiry or
deletion through the console or another client.

### Prepare the signed records

The supported evidence source is `signed_external`. An independent verifier
checks the backup tool's current recovery point and a recent isolated restore
drill. It signs [two records](#record-format) for the same protected VM and backup series.
Keep the signing key outside Terraform. Pin the public key, tenant, source
IDs and limits in a trusted runner. Generate a fresh unpredictable
`review_id` for each review and pass it to the verifier and Terraform.
Use 16 to 128 ASCII letters, digits, underscores or hyphens.
Reuse it only within that review. The provider checks equality and expiry.
The runner is responsible for preventing reuse of a previous challenge.

The optional [PostgreSQL walkthrough](https://github.com/mahveotm/terraform-provider-mtncloud/blob/main/examples/disaster-recovery-drill/postgresql.md)
uses the standalone `mtncloud-recovery-verifier` CLI on a trusted runner.
It captures and restores a test ledger between disposable VMs. Only
the sample application is covered. Keep its test key separate from any
production approver.

### Interpret the result

- The [example drill](#record-format) lost eight minutes of data and took 35 minutes to
  validate recovery. `max_rpo_minutes` limits both observed data loss and
  current backup age. `max_rto_minutes` limits elapsed recovery time.
  Durations round up. `max_drill_age_days` uses 24-hour days since validation.
- A valid signature authenticates the verifier's statements. The provider
  checks both records against the live tenant, project, instance and exact
  disk IDs. The running or stopped VM must have a single workload. The
  instance and embedded server must agree on the disks and sole root disk.
- Invalid signatures, malformed records, wrong review or source identity,
  impossible timestamps and an unreadable VM fail the read. Incomplete disk
  coverage, an unsettled VM or uncertain restore status set `complete` and
  `ready` to false. Review `unresolved` for the cause.
- Expiry, missed targets, failed application checks and other known policy
  failures appear in `violations`. A complete assessment can still fail.
  Gate on `ready`. The evidence digest covers the two signed records only.
  Age can change on refresh. Protect state and saved plans containing IDs,
  file paths, review inputs and derived findings.

## Check snapshot support

Before relying on instance snapshots, match the VM layout's
`provisionTypeCode` to its entry in `GET /api/provision-types` and
check `hasSnapshots`. In live testing, the OpenStack entry reported
`false` and MTN rejected a snapshot of a stopped VM. The tenant still
advertised an active OpenStack backup type. Backup types and instance
snapshots are separate capabilities.

## Roll back a stopped VM

Use [`mtncloud_instance_snapshots`](../data-sources/instance_snapshots.md)
with the source instance ID. Check that
the snapshot is complete and belongs to the intended VM. Keep an independent
backup and stop writes before taking a snapshot. A snapshot may be lost when
its source VM is deleted. VM and cloud capabilities vary.

**In-place recovery discards changes made since the snapshot.** Stop the
single-workload VM first. With Terraform 1.14 or later, put the following
action in a separate [provider configuration](getting-started.md) and
substitute verified values. All four fields are required. Use the exact
snapshot name and set `confirm` to `RESTORE <instance_id>/<snapshot_id>`.

```terraform
action "mtncloud_restore_snapshot" "rollback" {
  config {
    instance_id   = 123
    snapshot_id   = 456
    snapshot_name = "before-upgrade"
    confirm       = "RESTORE 123/456"
  }
}
```

Run `terraform apply -invoke=action.mtncloud_restore_snapshot.rollback`
once. Keep this action out of lifecycle triggers. Successful submission
only confirms that MTN acknowledged the request. Check MTN activity before
restarting, retrying, or deleting a recovery point. The provider serializes snapshot
creation, deletion and rollback per VM and checks for active restores before
each operation. A submitted rollback blocks further changes to that VM's
snapshots within the same client, even when its result is unclear. Separate
Terraform processes cannot share this lock. Verify application data before
returning the service to production.

## Record format

Supply two UTF-8 files of at most 64 KiB each in
[compact JWS format](https://www.rfc-editor.org/rfc/rfc7515.html#section-7.1).
Use the [Ed25519 algorithm identifier](https://www.rfc-editor.org/rfc/rfc9864.html#section-2.2)
and unpadded base64url for the raw 32-byte public key and each JWS segment.
Sign the encoded header, a period and the encoded payload with Ed25519.
Use exactly these protected header fields for the respective files.

```json
{"alg":"Ed25519","typ":"mtncloud-backup-v1+jws"}
```

```json
{"alg":"Ed25519","typ":"mtncloud-drill-v1+jws"}
```

Both payloads are flat JSON objects. The following example shows the
fields shared by both records. Merge them with the appropriate fields
below before signing. All fields are required. Replace example IDs, dates
and digests with verified values. Omit personal data, logs and secrets.

```json
{
  "console_origin": "https://console.cloud.mtn.ng",
  "tenant_id": 7001, "project_id": 41, "instance_id": 201,
  "volume_ids": [301, 302], "backup_id": 305,
  "review_id": "example_review_2026_01",
  "issued_at": "2026-01-10T12:00:00Z",
  "expires_at": "2026-01-10T12:10:00Z"
}
```

Use the canonical HTTPS origin and a stable positive numeric `backup_id`
for the external backup series. Each `point_id` identifies a particular
recovery point in that series. Start it with an ASCII letter or digit.
Subsequent characters may also include a period, underscore or hyphen.
If both records identify the same point, their transaction timestamps
must agree. All timestamps use RFC 3339.

**Backup fields** describe a verified successful backup recoverable
independently of the original VM. Set `consistent_at` to the latest
consistent application transaction in the backup. Job completion and
receipt issuance times cannot substitute for that timestamp.

```json
{
  "point_id": "point-104",
  "consistent_at": "2026-01-10T11:56:00Z",
  "successful": true, "independent": true
}
```

**Drill fields** describe a restore onto a distinct target without public
access or production routes. The verifier checks isolation, compares the
expected and recovered dataset digests and exercises an application read.
It records the simulated interruption, the last consistent transaction
recovered and when that read was validated. Use lowercase SHA-256 hex.

```json
{
  "point_id": "point-087", "target_instance_id": 901, "isolated": true,
  "expected_sha256": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
  "restored_sha256": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
  "application_read_ok": true,
  "interrupted_at": "2026-01-09T10:00:00Z",
  "recovered_through": "2026-01-09T09:52:00Z",
  "validated_at": "2026-01-09T10:35:00Z"
}
```
