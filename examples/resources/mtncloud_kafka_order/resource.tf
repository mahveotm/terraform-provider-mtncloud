# Set MTN_CLOUD_KAFKA_PASSWORD on the Terraform runner.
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
