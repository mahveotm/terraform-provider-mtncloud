resource "mtncloud_load_balancer_member" "web" {
  network_id       = var.network_id
  load_balancer_id = mtncloud_load_balancer.web.id
  pool_id          = mtncloud_load_balancer_pool.web.id
  name             = "web-member"
  address          = var.backend_ip
  port             = 8080
  weight           = 1
}
