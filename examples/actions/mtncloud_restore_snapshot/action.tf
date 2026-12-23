action "mtncloud_restore_snapshot" "rollback" {
  config {
    instance_id   = 123
    snapshot_id   = 456
    snapshot_name = "before-upgrade"
    confirm       = "RESTORE 123/456"
  }
}
