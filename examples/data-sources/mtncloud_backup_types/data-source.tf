data "mtncloud_backup_types" "visible" {}

output "backup_types_by_id" {
  value = { for item in data.mtncloud_backup_types.visible.backup_types : item.id => item.name }
}
