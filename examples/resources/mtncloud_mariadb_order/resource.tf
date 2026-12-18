# Supply MTN_CLOUD_MARIADB_PASSWORD_ORDERS securely to the Terraform runner.
# Verify version, sizing, client networks and cost before applying.
variable "group" { type = string }
variable "project" { type = string }
variable "network_id" { type = number }
variable "mariadb_plan" { type = string }

resource "mtncloud_mariadb_order" "orders" {
  name                  = "orders-db"
  group                 = var.group
  resource_pool         = var.project
  network_id            = var.network_id
  plan                  = var.mariadb_plan
  root_volume_size_gb   = 40
  mariadb_version       = "11.8 (Recommended)"
  database_name         = "orders"
  database_user         = "orders_app"
  database_password_env = "MTN_CLOUD_MARIADB_PASSWORD_ORDERS"
  allowed_cidrs         = ["10.60.50.0/24"]
  require_ssl           = true
}

output "mariadb_inventory_id" {
  value = mtncloud_mariadb_order.orders.id
}
