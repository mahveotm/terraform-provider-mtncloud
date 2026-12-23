---
page_title: "Network and subnet discovery"
description: "Disambiguate names and verify routing scope."
---

# Network and subnet discovery

## Identify the project

1. [Authenticate and list groups](getting-started.md). A group is a site
   for placing infrastructure. Inspect its [cloud IDs](../data-sources/groups.md).
2. Set the provider's `group` to the site name. Use
   [`mtncloud_projects`](../data-sources/projects.md) to find the project's
   numeric ID, code and cloud ID. If the group spans multiple clouds, set
   provider `cloud_id` to the intended cloud before resolving a project name.
3. Set either `project` or `resource_pool` on the provider to the project
   name or code. [`mtncloud_networks`](../data-sources/networks.md) inherits
   those defaults. Match the network name, CIDR and project ID to your inventory.

The `cloud_id` filter narrows discovery. VM and network creation use
the first cloud MTN Cloud reports for the group. Select a group with one
cloud before creating either resource.

## Inspect a network and its subnets

The singular [network lookup](../data-sources/network.md) inherits the
provider's cloud ID. It needs an explicit `resource_pool_id` to filter by
project. Replace the sample name and numeric IDs with your own.

```terraform
data "mtncloud_network" "app" {
  name             = "app"
  cloud_id         = 4
  resource_pool_id = 123
}

data "mtncloud_network_subnets" "app" {
  network_id = tonumber(data.mtncloud_network.app.id)
}

data "mtncloud_security_groups" "app" {
  resource_pool_id = 123
}

output "network_inventory" {
  value = {
    network_id      = data.mtncloud_network.app.id
    subnets         = data.mtncloud_network_subnets.app.network_subnets
    security_groups = data.mtncloud_security_groups.app.security_groups
  }
}
```

Run `terraform plan` and check `network_inventory`. The
[subnet](../data-sources/network_subnets.md) and
[security group](../data-sources/security_groups.md) lists use only explicit
filters. To use the provider project instead of a numeric project ID, set
`use_provider_project = true` on the list.

- A [VM](../resources/instance.md) uses the numeric network ID.
- A [router](../resources/router.md) takes internal subnet IDs. For a public
  gateway, use the [external network ID](../data-sources/external_network.md).
- A [private load balancer](private-load-balancing.md) requires a network
  with one subnet and permission to run `lboperate.terraform`. Test a request
  from a client with a route to the virtual IP before switching traffic.
