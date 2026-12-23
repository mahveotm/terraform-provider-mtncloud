# Use the load balancer and TCP pool from their respective examples.
resource "mtncloud_load_balancer_health_monitor" "web" {
  network_id       = var.network_id
  load_balancer_id = mtncloud_load_balancer.web.id
  pool_id          = mtncloud_load_balancer_pool.web.id
  name             = "web-monitor"
  type             = "TCP"
  delay            = 6
  timeout          = 3
  max_retries      = 2
}
