# Use the load balancer and TCP pool from their respective examples.
variable "backend_ip" {
  type        = string
  description = "Private IPv4 address of a server on the load balancer subnet."
}

resource "mtncloud_load_balancer_member" "web" {
  network_id       = var.network_id
  load_balancer_id = mtncloud_load_balancer.web.id
  pool_id          = mtncloud_load_balancer_pool.web.id
  name             = "web-member"
  address          = var.backend_ip
  port             = 8080
  weight           = 1
}
