# Use the network and load balancer from the mtncloud_load_balancer example.
resource "mtncloud_load_balancer_pool" "web" {
  network_id       = var.network_id
  load_balancer_id = mtncloud_load_balancer.web.id
  name             = "web-pool"
  protocol         = "TCP"
  algorithm        = "ROUND_ROBIN"
}
