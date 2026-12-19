# Set MTN_CLOUD_RABBITMQ_PASSWORD on the Terraform runner.
resource "mtncloud_rabbitmq_order" "service" {
  name                = "orders-rabbitmq"
  group               = var.group
  resource_pool       = var.project
  plan                = var.plan
  network_id          = var.network_id
  root_volume_size_gb = 20
  security_groups     = ["messaging-clients"]
  admin_username      = "brokeradmin"
  version             = "4.3.2"

  lifecycle {
    prevent_destroy = true
  }
}
