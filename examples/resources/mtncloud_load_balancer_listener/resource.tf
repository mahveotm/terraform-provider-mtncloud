resource "mtncloud_load_balancer_listener" "web" {
  network_id       = var.network_id
  load_balancer_id = mtncloud_load_balancer.web.id
  name             = "web-listener"
  protocol         = "TCP"
  port             = 80
  default_pool_id  = mtncloud_load_balancer_pool.web.id
}
