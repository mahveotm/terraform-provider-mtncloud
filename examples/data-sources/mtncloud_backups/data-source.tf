data "mtncloud_backups" "visible" {}

output "backups_by_id" {
  value = { for item in data.mtncloud_backups.visible.backups : item.id => item.status }
}
