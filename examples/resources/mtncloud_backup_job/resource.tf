resource "mtncloud_execute_schedule" "nightly" {
  name     = "nightly"
  cron     = "0 2 * * *"
  timezone = "Africa/Lagos"
}

resource "mtncloud_backup_job" "nightly" {
  name            = "Nightly backups"
  code            = "nightly"
  schedule_id     = tonumber(mtncloud_execute_schedule.nightly.id)
  retention_count = 7
}
