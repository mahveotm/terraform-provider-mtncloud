# Set MTN_CLOUD_KAFKA_PASSWORD on the Terraform runner.
# Confirm the selected version, sizing, security groups and cost in the catalog.
variable "group" { type = string }
variable "project" { type = string }
variable "network_id" { type = number }

resource "mtncloud_kafka_order" "service" {
  name                = "orders-kafka"
  group               = var.group
  resource_pool       = var.project
  plan                = "G4S8"
  network_id          = var.network_id
  root_volume_size_gb = 100
  security_groups     = ["messaging-clients"]
  admin_username      = "brokeradmin"
  version             = "4.3.1"

  lifecycle {
    prevent_destroy = true
  }
}
