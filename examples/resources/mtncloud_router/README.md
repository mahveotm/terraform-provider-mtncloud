# Router with existing networks

Create one router, attach all the subnets of an existing internal network
and connect an external gateway. Review the resulting routes and firewall
rules before exposing any workloads. Use Terraform 1.5 or later and
[configure authentication](../../../docs/guides/getting-started.md) with
permission to list projects and networks and manage routers.

Copy [resource.tf](resource.tf) into an empty directory with its own state.
Replace the example values in `terraform.tfvars`.

```hcl
group                 = "MTNNG_CLOUD_AZ_1"
resource_pool         = "my-project"
internal_network_name = "app-net"
external_network_name = "public-network-01"
```

The project name or code must match one project in the group. Set
`cloud_id` to narrow the search if needed. Check that the internal network
belongs to this project and all its subnets are available for attachment.
Choose a gateway from [the external networks](../../../docs/data-sources/external_networks.md)
in the same project. The router uses the numeric gateway ID from MTN Cloud.

```sh
terraform init
terraform validate
terraform plan -out=router.tfplan
```

Expect one addition. Confirm the gateway, cloud and subnet IDs before
running `terraform apply router.tfplan`. Check the assigned addresses
and routes. An unchanged `terraform plan -detailed-exitcode` exits with
code 0. Keep the state and saved plan private.

Before removing the router, move any traffic that depends on it. Review
`terraform plan -destroy` and run `terraform destroy` in the same directory.
Confirm the router is gone and the existing networks remain.
