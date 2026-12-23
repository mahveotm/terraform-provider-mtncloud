# Connect two networks to shared services

Give build and test environments a route to a central service such as an
internal DNS resolver. Each network gets its own router. The peering group
uses the services router as the hub.

```text
Build  10.57.20.0/24 ── build router ──┐
                                       ├── services router ── 10.57.10.0/24
Test   10.57.30.0/24 ── test router ───┘
```

This example creates networking only. It does not deploy a resolver,
workloads, firewall rules or external gateways. All internal networks
attached to a member router participate, so keep these routers dedicated
to the exercise.

## Plan the topology

Use Terraform 1.5 or later and [configure a token file](../../docs/guides/getting-started.md)
with permission to manage networks and routers and run the Network Peering
catalog workflow. Choose a test project in a group with one cloud.
Check that the `demo-*` names and `demo-services` peering group are free.
Review the ranges against existing routes and edit `local.networks` in
[main.tf](main.tf) if needed. The plan checks for exact CIDR matches under
other network names in the project. It cannot detect partial overlap or
routes outside the project.

Use dedicated state and adapt these inputs in `terraform.tfvars`.

```hcl
group   = "MTNNG_CLOUD_AZ_1"
project = "integration"
```

```sh
terraform init
terraform plan
terraform apply
terraform output network_ids
terraform output router_ids
```

Expect seven resources comprising three networks, three routers and one
peering group. The data sources check each network ID and subnet count
before the router attaches it.

## Check connectivity

1. Compare the output IDs with the router attachments and MTN catalog order.
   Confirm the services router is the hub. Network labels show membership
   but cannot confirm the design or hub.
2. For a DNS exercise, place a test resolver on the services network and
   one client on each spoke. Allow TCP and UDP port 53 from both spoke
   ranges to the resolver. Check default groups and outbound rules too.
3. From each client, run `dig @<resolver-ip> <test-name>` and repeat with
   `+tcp`. Compare the answers with a known record. Verify that a service
   intended to stay private to one spoke is unreachable from the other.
   Enforce that restriction with access rules independently of peering.
4. Remove any test workloads and extra interfaces before running
   `terraform destroy` here. Changing the hub or design replaces the
   peering group and can interrupt access.
