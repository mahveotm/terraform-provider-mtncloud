# Set MTN_CLOUD_BOOST_CACHE_PASSWORD securely on the Terraform runner.
# Verify plan, version and cost in the target project before applying.
variable "group" { type = string }
variable "project" { type = string }
variable "network_id" { type = number }
variable "cache_plan" { type = string }
variable "valkey_version" { type = string }

resource "mtncloud_boost_cache_order" "sessions" {
  name                = "sessions"
  group               = var.group
  resource_pool       = var.project
  network_id          = var.network_id
  plan                = var.cache_plan
  root_volume_size_gb = 20
  valkey_version      = var.valkey_version
  admin_username      = "cacheadmin"
}

output "cache_inventory_id" {
  value = mtncloud_boost_cache_order.sessions.id
}
