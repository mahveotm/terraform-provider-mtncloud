---
page_title: "Network and subnet discovery"
description: "Disambiguate names and verify routing scope."
---

# Network and subnet discovery

Use `mtncloud_projects` and `mtncloud_networks` to identify the group,
cloud and project. Replace the sample values with your inventory.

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
```

Confirm the expected CIDR and group IDs before planning a router. Use
numeric subnet IDs for router interfaces and the external network lookup
for its gateway. The project alias supplies the provider's resource pool
default. New inventory lists only apply their documented filters. Specify
the project ID on security group queries.

Private load balancers require one subnet and permission to execute the
public MTN load balancer task. A successful lookup confirms control plane
visibility. Test a request from a host with a route to the VIP before
switching traffic.
