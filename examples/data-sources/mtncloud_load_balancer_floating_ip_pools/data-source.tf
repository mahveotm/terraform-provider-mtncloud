# Replace 123 with the private network ID of the load balancer.
data "mtncloud_load_balancer_floating_ip_pools" "edge" {
  network_id = 123
}

output "available_pools" {
  value = data.mtncloud_load_balancer_floating_ip_pools.edge.pools
}
