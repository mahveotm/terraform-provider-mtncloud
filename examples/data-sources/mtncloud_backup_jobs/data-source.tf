data "mtncloud_backup_jobs" "visible" {}

output "backup_jobs_by_id" {
  value = { for item in data.mtncloud_backup_jobs.visible.backup_jobs : item.id => item.name }
}
