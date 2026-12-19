---
page_title: "Backup and recovery"
description: "Schedule backups, check recovery points and submit a one-time VM rollback."
---

# Backup and recovery

Create a backup job with a positive retention count and an optional execute schedule.
Assign sources separately in MTN and refresh the job. Its computed
`backup_ids` contains the assigned backup IDs. An empty set means the job
protects no sources. A null value means MTN omitted assignment details.
A scheduled job with no sources produces a warning. Check
`mtncloud_backup_jobs`, `mtncloud_backup_types`, `mtncloud_backups`,
`mtncloud_backup_results` and `mtncloud_backup_restores` before relying on a policy.
Assignment alone does not prove a successful backup or restore.
Lowering retention can expire older recovery points. Detach sources before deleting a job.

## Check snapshot support

Before relying on instance snapshots, match the VM layout's
`provisionTypeCode` to its entry in `GET /api/provision-types` and
check `hasSnapshots`. In live testing, the OpenStack entry reported
`false` and MTN rejected a snapshot of a stopped VM. The tenant still
advertised an active OpenStack backup type. Backup types and instance
snapshots are separate capabilities.

## Roll back a stopped VM

Use `mtncloud_instance_snapshots` with the source instance ID. Check that
the snapshot is complete and belongs to the intended VM. Keep an independent
backup and stop writes before taking a snapshot. A snapshot may be lost when
its source VM is deleted. VM and cloud capabilities vary.

**In-place recovery discards changes made since the snapshot.** Stop the
single-workload VM first. With Terraform 1.14 or later, put the following
action in a separate recovery configuration and substitute verified values.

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
