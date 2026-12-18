# Select a network directly.
data "mtncloud_network_subnets" "example" {
  network_id = 123
}

# Resolve a project within the provider group.
data "mtncloud_network_subnets" "app" {
  resource_pool = "pool-208"
}

output "network_by_subnet_id" {
  value = { for s in data.mtncloud_network_subnets.app.network_subnets : s.id => s.network_id }
}
