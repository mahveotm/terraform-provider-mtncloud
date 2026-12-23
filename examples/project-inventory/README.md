# Review VM network attachments

Use Terraform 1.5 or later. [Configure a read-only token](../../docs/guides/getting-started.md)
that can list groups, projects, networks and instances. Copy [main.tf](main.tf)
to a private directory with no existing state. Replace the sample group
and project. For a group with multiple clouds, set `cloud_id` in the
provider block to the numeric ID of the cloud that contains the project.

```sh
terraform init
terraform validate
terraform plan -var='group=MTNNG_CLOUD_AZ_1' -var='project=integration'
```

Inspect the proposed outputs without applying. The provider filters visible
VMs and networks by group and project. Missing placement information or
restricted read access can leave objects out of the results.

Match each VM's network IDs to the network list. Investigate unexpected
interfaces and any `public_ip_reported = true`. A false result means
the VM inventory returned no public address. Check routes, NAT and load
balancers separately.
