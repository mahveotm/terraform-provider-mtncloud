# Use existing, dedicated routers with non-overlapping internal networks.
variable "hub_router_id" { type = number }
variable "spoke_router_id" { type = number }

resource "mtncloud_network_peering" "private" {
  name          = "private"
  router_ids    = [var.hub_router_id, var.spoke_router_id]
  design        = "hub_and_spoke"
  hub_router_id = var.hub_router_id
}
