resource "mtncloud_load_balancer_l7_policy" "private" {
  network_id       = 123
  load_balancer_id = "lb-id"
  listener_id      = "http-listener-id"
  name             = "reject-private"
  position         = 1
  host             = "web.example.org"
  path_prefix      = "/private"
  action           = "REJECT"
}
