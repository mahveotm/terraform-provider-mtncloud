resource "mtncloud_network_peering" "private" {
  name          = "private"
  router_ids    = [tonumber(mtncloud_router.app.id), tonumber(mtncloud_router.db.id)]
  design        = "hub_and_spoke"
  hub_router_id = tonumber(mtncloud_router.app.id)
}
