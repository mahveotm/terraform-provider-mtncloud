data "mtncloud_storage_servers" "visible" {}

output "storage_servers_by_id" {
  value = { for item in data.mtncloud_storage_servers.visible.storage_servers : item.id => item.name }
}
