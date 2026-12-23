# MTN Cloud examples

Start with the [read-only first plan](../README.md#quick-start). Choose a
[deployment tutorial](../README.md#deployment-tutorials) or one of the
examples below. Check the [verification matrix](../docs/guides/support.md)
for the operations your tenant needs.

## Run a standalone example

1. Copy one directory containing `main.tf` into a new private working
   directory. Use the Terraform version in `required_version`. The
   [router example](./resources/mtncloud_router/) uses `resource.tf`.
2. [Configure a token file](../docs/guides/getting-started.md) for the
   intended tenant. Grant only the permissions that the example needs.
   Replace sample addresses, IDs and project names with your own values.
3. Run `terraform init` and `terraform validate`. Check the selected
   provider version in `.terraform.lock.hcl`. Follow the example README
   for plan inputs and expected changes. A read-only review needs no apply.
4. Check costs and deletion risks before applying. Keep state and saved
   plans private. After cleanup, confirm removal in MTN Cloud. If an
   operation times out, [reconcile it](../docs/guides/recovery.md)
   before retrying.

The [resources](./resources), [data sources](./data-sources),
[ephemeral resources](./ephemeral-resources) and [actions](./actions)
directories also supply snippets for the Registry reference. Add a snippet to a configured module,
define any referenced variables and resources, and provide any local
files it reads. Check that your installed release includes the feature.
See [billing and spending controls](../docs/guides/billing.md) for the
version requirements of the invoice examples.

## Deployment reviews

- [Pin tenant and project approvals](./secure-tenant-baseline).
- [Review access and reconcile activity](./privileged-access-review).
- Check [private VM exposure](./vm-exposure-review) and
  [recovery objectives](./recovery-readiness) separately or
  [require both before promotion](./production-readiness).

## Tenant, placement and credential controls

- [Restrict the authenticated tenant and placements](../docs/index.md#tenant-and-placement-controls)
  and [review visible infrastructure](../docs/data-sources/placement_review.md).
- [Rotate a disabled test credential](./credential-rotation). This
  walkthrough writes to the credential store.
- [Read an existing Cypher secret for one operation](../docs/ephemeral-resources/cypher_secret.md)
  and pass it to a [write-only credential](../docs/resources/credential.md) using Terraform 1.11+.

## Security reviews

- [Review VM exposure](../docs/data-sources/instance_exposure.md) against allowed
  ingress, egress and public IP policy, including the project default group.
- [Check separation of duties](../docs/data-sources/access_review.md) across
  visible users and compare them with an independent roster.
- [Reconcile activity with external approvals](../docs/data-sources/privileged_activity.md)
  over a closed time window. MTN does not report historical actor privileges.

By default, the deployment reviews use postconditions to fail the plan
on incomplete evidence or a policy violation. Require a successful fresh
plan before promotion. The reviews leave infrastructure unchanged.
Restrict access to plans and state containing IDs, permissions and
network ranges.

## Existing infrastructure and private services

- Start with the [adoption guide](../docs/guides/adoption.md) and
  [lifecycle matrix](../docs/guides/support.md). See [acceptance testing](../contributing/acceptance-testing.md)
  for the opt-in monitoring and catalog checks.
- [Manage selected settings on an existing VM](../docs/resources/instance_settings.md)
  without taking ownership of VM deletion.
- [Distribute private traffic across existing servers](./private-load-balancer).
  Check the backend health and the cost of the load balancer before deploying.
- [Expose an HTTPS service](./public-https) with TLS passthrough. Use
  [host and path policies](../docs/resources/load_balancer_l7_policy.md)
  on an `HTTP` or `TERMINATED_HTTPS` listener that can inspect the request.
  [Member groups](../docs/resources/load_balancer_member_group.md) register
  an instance or cluster role in a pool.

## Backup and storage

- [Protect VM deletion and replacement](../docs/resources/instance.md#recovery-protection)
  with signed recovery evidence and live disk and restore checks.
- [Verify a PostgreSQL application restore](./disaster-recovery-drill/postgresql.md)
  on two disposable private VMs with the separate recovery verifier CLI.
- [Check recovery readiness](../docs/data-sources/recovery_readiness.md) for a VM
  using [signed backup and drill records](../docs/guides/snapshot-recovery.md#verify-recovery-readiness).
  Require `ready` before promoting a change.
- [Schedule backups and recover a stopped VM](../docs/guides/snapshot-recovery.md).
  Assign sources separately. The explicit restore action requires Terraform 1.14+.
- [Manage independent block storage](../docs/guides/block-storage.md) on eligible
  storage servers. Review the preview limitations before planning a migration.

## Service catalog

New catalog orders warn when MTN cannot provide a verified price. Set
[`require_verified_catalog_price`](../docs/index.md#catalog-spending-controls)
to true to block all ten order resources from making new purchases while
quotes are unavailable. Run [`make catalog-check`](../contributing/acceptance-testing.md)
for a GET-only check of the ten forms. See the [per-product evidence](../docs/guides/support.md#catalog-orders).

- [Self-managed Kubernetes](../docs/resources/kubernetes_order.md) and
  [MTN Container Engine](../docs/resources/container_engine_order.md) use separate
  forms. Container Engine tracks the receipt only. Verify cluster readiness,
  access and cleanup separately. For a verified existing cluster, see
  [access and maintenance](../docs/guides/kubernetes.md#access-and-maintenance)
  before invoking a Kubernetes change action with Terraform 1.14 or later.
- [NFS and SMB discovery](../docs/guides/file-storage.md) reads file share
  options. Omitting client IPs would allow all clients according to MTN.
- [RabbitMQ](../docs/resources/rabbitmq_order.md) and
  [Kafka](../docs/resources/kafka_order.md) are billable order previews.
  Both track inventory receipts only. Check service readiness separately
  and remove infrastructure through MTN Cloud. RabbitMQ supports one node.
  Kafka requires a security group and at least 100 GB of root storage.
  MTN adds a 60 GB data disk.
- [MongoDB](../docs/resources/mongodb_order.md) requires authentication, TLS
  and explicit client prefixes. [Managed databases](../docs/resources/managed_database_order.md)
  track MySQL or PostgreSQL application membership. Forgetting an application
  leaves its infrastructure running and billable.
- Preview orders for [Boost Cache](../docs/resources/boost_cache_order.md),
  [MySQL](../docs/resources/mysql_order.md), [PostgreSQL](../docs/resources/postgresql_order.md)
  and [MariaDB](../docs/resources/mariadb_order.md). Use a runner environment
  variable or a write-only password with Terraform 1.11+. A running VM
  does not confirm that a database or cache accepts connections.
- Destroy is blocked by default. Apply `allow_forget = true` to leave the
  service running and billable, or separately confirm the original VM with
  `delete_instance_id` for permanent removal where creation evidence permits.
  Imported receipts cannot authorize VM deletion.
- [List applications](../docs/data-sources/apps.md) or
  [inspect one](../docs/data-sources/app.md) by application ID or a verified
  workflow link. Supply known member IDs to detect additions and removals.
  A matching name alone never identifies an application's owner.
- [Browse products](../docs/data-sources/catalog_items.md), [inspect a product's inputs](../docs/data-sources/catalog_item.md)
  and [look up field choices](../docs/data-sources/catalog_options.md). Keep secrets
  out of `form_values`. They would appear in request URLs and Terraform state.
- [List existing orders](../docs/data-sources/catalog_orders.md) or [check one inventory item](../docs/data-sources/catalog_order.md)
  by its inventory ID. An `ORDERED` status alone does not confirm workflow success.

These data sources are read-only. [Network peering](../docs/resources/network_peering.md)
submits orders internally when you apply changes. If an order times out,
check **Catalog > Inventory** and router membership before retrying.

## Compute and networking

- [Review a project](./project-inventory) with read-only credentials.
  Match VMs to networks and flag reported public addresses.
- [Run an integration test](./temporary-vm) on a VM that requests shutdown
  after one day and expiry after two. Clean up as soon as the test ends.
- [Put two API servers behind an existing gateway](./private-api).
  Select separate placements and allow TCP 443 from the gateway's private IP.
- [Build a three-tier network](./three-tier-application) with separate
  web, application and database subnets behind an internal router.
- [Connect two networks to shared services](./shared-services-network)
  with a dedicated hub router and two spokes.

## Automation and recovery

- [Rehearse a restore](./disaster-recovery-drill) on a separate network.
  Start a stopped VM, check recovered data and record the recovery time.
- [Prepare a Linux worker at provisioning time](./automated-provisioning)
  with a task that creates sample input on the new VM.
- [Schedule a batch report](./scheduled-batch-processing) on that worker
  or an existing VM. Test it manually before enabling the daily job.
- [Monitor an HTTPS endpoint](./resources/mtncloud_monitoring_check/resource.tf)
  with a recurring availability check.

## Basic VM example

Save the following as `main.tf` in a new directory. Choose an existing
private network in a test project and a group with one cloud. Use
[project inventory](./project-inventory) to find the network ID and
[plan discovery](../docs/data-sources/plans.md) to find the plans available
for your VM type. Replace all sample values. For `source`, use the
administrator's IPv4 address as seen by the VM over the private access
path, with the `/32` prefix length.

The security group allows SSH to destination port 22. Leave `port_range`
unset so the client can choose its source port. Check the project default
group for broader access. Both groups remain attached to the VM.

Creating an enabled rule requires access to the Security Groups catalog workflow.
Version 0.6.5 exposes `cloud_rule_id`. Starting in v0.7.0, check
`cloud_synced` to see whether the rule has synchronized. Test traffic
even after MTN Cloud reports the rule. For existing rules,
[review the replacement steps](../docs/resources/security_group_rule.md#correcting-an-existing-rule).

```hcl
terraform {
  required_version = ">= 1.5"
  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = ">= 0.6.5, < 0.8.0"
    }
  }
}

provider "mtncloud" {
  # Use the same MTN_CLOUD_TOKEN_FILE as the first plan.
  group         = "MTNNG_CLOUD_AZ_1"
  resource_pool = "my-project"

  default_labels = ["terraform"]
  default_tags = {
    managed_by = "terraform"
    team       = "platform"
  }
}

resource "mtncloud_security_group" "web" {
  name        = "web-servers"
  description = "SSH from one administrator address"
}

resource "mtncloud_security_group_rule" "ssh" {
  security_group_id      = mtncloud_security_group.web.id
  name                   = "allow-ssh"
  direction              = "ingress"
  policy                 = "accept"
  protocol               = "tcp"
  destination_port_range = "22"
  source_type            = "cidr"
  source                 = "203.0.113.10/32"
  destination_type       = "instance"
  ethertype              = "IPv4"
  enabled                = true
}

resource "mtncloud_instance" "web" {
  name       = "web-01"
  type       = "MTN-CS10"
  plan       = "G2S4"
  network_id = 123 # Replace with an active network ID in this project.

  security_group = mtncloud_security_group.web.name
  labels         = ["web"]

  depends_on = [mtncloud_security_group_rule.ssh]
}
```

Run `terraform init`, `terraform validate` and `terraform plan`. Expect one
group, one ingress rule and one VM. Check quota and price before running
`terraform apply`. Verify SSH from the approved address and test denial
from another host. The rule provides no login credentials or route.
Preserve any required data, then run `terraform destroy` in this directory
and confirm removal of all three objects.

## Import by ID

Define the matching resource in your configuration first. Verify the tenant
and replace the example IDs before running a command. Choose only the
resource you intend to manage. Importing the full VM gives Terraform
permission to delete it. To limit ownership, [import VM settings](../docs/guides/adoption.md).

**Review replacements before applying.** With v0.6.5, adding
`create_backup`, `shutdown_days` or `expire_days` to an existing VM
when the setting is missing from state can cause replacement. This
includes `create_backup = false`. Omit unrecorded settings and verify them
in MTN Cloud. For VMs and networks, keep the project name or code exactly
as recorded. Starting in v0.7.0, [additional plan checks](../docs/guides/upgrading.md)
block changes to unrecorded VM creation settings.

```bash
terraform import mtncloud_instance.web 123
terraform import mtncloud_network.app 99
terraform import mtncloud_security_group.web 42
terraform import mtncloud_storage_bucket.archive 7
terraform import mtncloud_archive_bucket.vault 12
```

For a [security group rule](../docs/resources/security_group_rule.md#import),
include the group ID and the complete rule identity. Run `terraform plan`
after import and investigate any unexpected changes.

## Router gateways

External router gateways can be discovered by name with
`mtncloud_external_network`, or listed with `mtncloud_external_networks`. See the
[router example](./resources/mtncloud_router/README.md) for the complete
workflow using existing networks.

## AI coding assistants

The optional [MTN Cloud Terraform skill](../skills/mtncloud-terraform/SKILL.md)
helps review HCL for project selection, access, recovery and storage.
