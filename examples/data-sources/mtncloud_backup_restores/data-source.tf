data "mtncloud_backup_restores" "visible" {}

output "backup_restores_by_id" {
  value = { for item in data.mtncloud_backup_restores.visible.backup_restores : item.id => item.status }
}
