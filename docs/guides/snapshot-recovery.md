---
page_title: "Backup and recovery"
description: "Schedule backups, check recovery points and submit a one-time VM rollback."
---

# Backup and recovery

Create a backup job with a positive retention count and an optional execute schedule.
Assign sources separately in MTN. An empty job protects no data. Check
`mtncloud_backup_jobs`, `mtncloud_backup_types`, `mtncloud_backups`,
`mtncloud_backup_results` and `mtncloud_backup_restores` before relying on a policy.
Lowering retention can expire older recovery points. Detach sources before deleting a job.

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
restarting, retrying, or deleting a recovery point. Separate Terraform
processes cannot share an in-memory lock. Verify application data before
returning the service to production.
