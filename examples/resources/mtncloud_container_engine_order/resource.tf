# Confirm the selected version, sizing, security groups and cost in the catalog.
variable "group" { type = string }
variable "project" { type = string }
variable "network_id" { type = number }

resource "mtncloud_container_engine_order" "service" {
  name                = "private-platform"
  group               = var.group
  resource_pool       = var.project
  network_id          = var.network_id
  cluster_layout      = "single"
  kubernetes_version  = "1.35.3"
  plan                = "G2S2"
  root_volume_size_gb = 30
  security_groups     = ["cluster"]
  worker_count        = 3
  worker_plan         = "G2S4"
  pod_cidr            = "10.244.0.0/16"
  service_cidr        = "10.96.0.0/12"

  enable_autoscaler    = true
  autoscaler_min_nodes = 2
  autoscaler_max_nodes = 5

  lifecycle {
    prevent_destroy = true
  }
}
