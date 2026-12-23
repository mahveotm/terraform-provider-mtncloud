# Connect three application tiers

[Follow the step-by-step tutorial](../../docs/guides/private-networking.md) for setup, verification and cleanup.

Create three private networks, an internal router and one VM per tier.
Each VM has a dedicated security group alongside the project default.
The example provisions the network and compute resources. Supply your own
web, application and database software.

| Destination | Subnet | Allowed source in the added rule | TCP port |
| --- | --- | --- | --- |
| Web | 10.42.10.0/24 | Clients on the web subnet | 443 |
| Application | 10.42.20.0/24 | Web subnet | 8443 |
| Database | 10.42.30.0/24 | Application subnet | 5432 |

## Before applying

- Choose a test project that supports `openstackPrivate` networks. Check
  that the three ranges are unused and the `demo-*` names are available.
  Edit `local.tiers` in [main.tf](main.tf) to change the ranges or ports.
- Review the project's default ingress and egress rules. The router connects
  all three subnets. A broader default allow rule can permit direct web
  access to the database despite the narrower rules above.
- Arrange console access or another private administration path. The example
  requests no external gateway or floating IPs and disables the management
  agent. Use an image that can start without internet access.

Use Terraform 1.5 or later and [configure a token file](../../docs/guides/getting-started.md)
with permission to manage networks, routers, security groups and VMs and
run the Security Groups catalog workflow. Choose a group with one cloud.
Adapt these values in a local `terraform.tfvars` and use a dedicated state.

```hcl
group         = "MTNNG_CLOUD_AZ_1"
project       = "integration"
instance_type = "MTN-CS10"
plan_name     = "G2S4"
```

```sh
terraform init
terraform plan
terraform apply
terraform output tier_addresses
```

## Verify the paths

Expect 13 managed resources. Check that each VM has one private interface
and the router has three internal subnets and no external gateway.
After starting listeners on the listed ports, use the output addresses
to test the following paths from inside the project.

- From a client on the web subnet, connect to the web VM on 443.
- From the web VM, connect to the application VM on 8443.
- From the application VM, connect to the database VM on 5432.
- From the web VM, confirm that the same database listener rejects or
  times out on 5432. If it connects, inspect all attached groups before use.

Run `terraform destroy` in this directory to remove the demo. Preserve
any data you need first.
