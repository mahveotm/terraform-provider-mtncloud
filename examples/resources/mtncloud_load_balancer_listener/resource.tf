# Use the load balancer and TCP pool from their respective examples.
resource "mtncloud_load_balancer_listener" "web" {
  network_id       = var.network_id
  load_balancer_id = mtncloud_load_balancer.web.id
  name             = "web-listener"
  protocol         = "TCP"
  port             = 80
  default_pool_id  = mtncloud_load_balancer_pool.web.id
}

# For termination, use an HTTP pool and a TLS container from the listener form.
# Select protocol = "TERMINATED_HTTPS", port = 443, and set tls_certificate_ref.
# For passthrough, use HTTPS on the listener and pool and configure TLS on each backend.
