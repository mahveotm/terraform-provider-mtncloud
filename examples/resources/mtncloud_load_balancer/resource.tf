variable "network_id" {
  type        = number
  description = "Existing private network ID with one subnet."
}

resource "mtncloud_load_balancer" "web" {
  network_id = var.network_id
  name       = "web-loadbalancer"
}
