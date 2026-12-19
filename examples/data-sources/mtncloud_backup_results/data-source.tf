data "mtncloud_backup_results" "visible" {}

output "backup_results_by_id" {
  value = { for item in data.mtncloud_backup_results.visible.backup_results : item.id => item.status }
}
