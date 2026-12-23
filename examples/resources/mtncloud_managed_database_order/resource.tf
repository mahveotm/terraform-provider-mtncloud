# Set MTN_CLOUD_MANAGED_DATABASE_PASSWORD on the Terraform runner.
# Confirm the selected version, sizing, security groups and cost in the catalog.
variable "group" { type = string }
variable "project" { type = string }
variable "network_id" { type = number }
variable "plan" { type = string }

resource "mtncloud_managed_database_order" "service" {
  name                = "orders"
  group               = var.group
  resource_pool       = var.project
  plan                = var.plan
  network_id          = var.network_id
  root_volume_size_gb = 20
  security_groups     = ["database-clients"]
  admin_username      = "dbadmin"
  version             = "17"
  engine              = "postgres"
  node_count          = 1

  lifecycle {
    prevent_destroy = true
  }
}
