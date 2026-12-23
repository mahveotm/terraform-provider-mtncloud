# Add this to the load balancer example only after securing the service.
# An existing router must connect the private network to the external pool.
# If Terraform also creates the router, depend on it before allocating the IP.
variable "external_pool_id" {
  type        = string
  description = "Pool ID from mtncloud_load_balancer_floating_ip_pools."
}

resource "mtncloud_load_balancer_floating_ip" "edge" {
  network_id       = var.network_id
  load_balancer_id = mtncloud_load_balancer.web.id
  pool_id          = var.external_pool_id
}
