# Place two API servers behind an existing gateway

Use an existing private network and two placements in separate fault domains.
Confirm the gateway can reach both placements. Check the default security
group first. It stays attached and a broader allow rule can still expose
the servers.

Use Terraform 1.5 or later and [configure a token file](../../docs/guides/getting-started.md)
with permission to list networks, manage VMs and security groups and run
the Security Groups catalog workflow. Choose a group with one cloud.
Replace these values in a local `terraform.tfvars`. Use the source IP the
servers see after gateway address translation.

```hcl
group         = "MTNNG_CLOUD_AZ_1"
project       = "integration"
network_id    = 123
instance_type = "MTN-CS10"
plan_name     = "G2S4"
gateway_ip    = "10.20.1.5"
zones         = ["replace-with-domain-a", "replace-with-domain-b"]
```

Run `terraform init` and `terraform plan` in an isolated state. Expect two VMs,
one security group and one rule allowing TCP destination port 443 from the
gateway. If updating the old example,
[review the rule replacement](../../docs/resources/security_group_rule.md#correcting-an-existing-rule).
Reordering the zones replaces VMs.
No floating IP is requested. If MTN reports one after creation, Terraform
stops without rolling back the VM. Isolate it and investigate.

After reviewing the plan, run `terraform apply`. The management agent is
disabled. Arrange private administration and patching for each VM.
Install the application and TLS certificates,
then register both backends with the gateway. Verify HTTPS from the gateway
and confirm an unrelated host cannot connect. Drain each backend in turn
and check that the other continues serving requests.

To clean up, drain and unregister both servers at the gateway. Save any
required data, then run `terraform destroy` and verify that the VMs and
security group are gone. The existing gateway and network remain.
