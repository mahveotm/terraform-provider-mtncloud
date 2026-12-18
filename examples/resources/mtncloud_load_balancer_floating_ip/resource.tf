resource "mtncloud_load_balancer_floating_ip" "edge" {
  network_id       = var.network_id
  load_balancer_id = mtncloud_load_balancer.web.id
  pool_id          = var.external_pool_id
  depends_on       = [mtncloud_router.edge]
}
