resource "mtncloud_load_balancer" "web" {
  network_id = var.network_id
  name       = "web-loadbalancer"
}
