# Terraform Provider for MTN Cloud

Community Terraform provider for [MTN Cloud](https://console.cloud.mtn.ng).

> Unofficial community project. Not affiliated with MTN Nigeria.

## Status

- Discover [projects](docs/data-sources/projects.md), [available plans](docs/data-sources/plans.md),
  [instances](docs/data-sources/instances.md), [networks](docs/data-sources/networks.md)
  and [routers](docs/data-sources/routers.md). Use `name_regex` to narrow a list.
- Provision [instances](docs/resources/instance.md) with multiple interfaces and data
  disks. Manage power and floating IPs on existing instances.
- Manage networks, security group activation and security group rules.
- Update [router](docs/resources/router.md) attachments in place and connect routers
  with [network peering](docs/resources/network_peering.md).
- Manage S3-compatible storage buckets and archive buckets.
- Manage [MOS buckets and dedicated object keys](docs/guides/mos.md) directly.

## Examples by task

### Deployment reviews

- [Pin tenant and project approvals](examples/secure-tenant-baseline) and
  [rotate a credential](examples/credential-rotation).
- [Review access and reconcile activity](examples/privileged-access-review).
- Check [private VM exposure](examples/vm-exposure-review) and
  [recovery objectives](examples/recovery-readiness) separately or
  [require both before promotion](examples/production-readiness).
- [Protect a VM against deletion or replacement](docs/resources/instance.md#recovery-protection)
  by requiring current, signed recovery records.

#### Validate review examples before release

The VM, activity and recovery checks need the development checkout until
v0.7.0 is published. Run `make examples` from the repository root to
validate the standalone modules locally without credentials. To run a
read-only plan, prepare the private inputs in the selected example's
README and use a temporary CLI override. Skip `terraform init` with this
override. Keep the override scoped to the test shell.

```sh
(
  set -eu
  work=$(mktemp -d)
  trap 'rm -rf "$work"' EXIT
  go build -o "$work/terraform-provider-mtncloud" .
  export TF_CLI_CONFIG_FILE="$work/dev.tfrc"
  printf 'provider_installation {\n  dev_overrides {\n    "mahveotm/mtncloud" = "%s"\n  }\n}\n' "$work" > "$TF_CLI_CONFIG_FILE"
  terraform -chdir=examples/vm-exposure-review validate
  terraform -chdir=examples/vm-exposure-review plan -input=false -var-file=/secure/review.tfvars
)
```

### Tenant, placement and credential controls

- [Restrict the authenticated tenant and placements](docs/index.md#tenant-and-placement-controls)
  and [review visible infrastructure](docs/data-sources/placement_review.md).
- [Read an existing Cypher secret for one operation](docs/ephemeral-resources/cypher_secret.md)
  and pass it to a [write-only credential](docs/resources/credential.md) using Terraform 1.11+.

### Security reviews

- [Review VM exposure](docs/data-sources/instance_exposure.md) against allowed
  ingress, egress and public IP policy, including the project default group.
- [Check separation of duties](docs/data-sources/access_review.md) across
  visible users and compare them with an independent roster.
- [Reconcile activity with external approvals](docs/data-sources/privileged_activity.md)
  over a closed time window. MTN does not report historical actor privileges.

Each example uses a Terraform postcondition to block promotion when evidence
is incomplete or a policy check fails. The reviews leave infrastructure
unchanged. Restrict access to plans and state containing IDs, permissions
and network ranges.

### Existing infrastructure and private services

- Start with the [adoption guide](docs/guides/adoption.md) and
  [lifecycle matrix](docs/guides/support.md). See [acceptance testing](contributing/acceptance-testing.md)
  for the opt-in monitoring and catalog checks.

- [Manage selected settings on an existing VM](docs/resources/instance_settings.md)
  without taking ownership of VM deletion.
- [Distribute private traffic across existing servers](examples/private-load-balancer).
  Check the backend health and the cost of the load balancer before deploying.

- [Expose HTTPS services](examples/public-https) and manage
  [host and path policies](docs/resources/load_balancer_l7_policy.md).
  [Member groups](docs/resources/load_balancer_member_group.md) register
  an instance or cluster role in a pool.

### Backup and storage

- [Verify a PostgreSQL application restore](examples/disaster-recovery-drill/postgresql.md)
  on two disposable private VMs with the separate recovery verifier CLI.
- [Check recovery readiness](docs/data-sources/recovery_readiness.md) for a VM
  using [signed backup and drill records](docs/guides/snapshot-recovery.md#verify-recovery-readiness).
  Require `ready` before promoting a change.
- [Schedule backups and recover a stopped VM](docs/guides/snapshot-recovery.md).
  Assign sources separately. The explicit restore action requires Terraform 1.14+.
- [Manage independent block storage](docs/guides/block-storage.md) on eligible
  storage servers. Review the preview limitations before planning a migration.

### Service catalog

New catalog orders warn when MTN cannot provide a verified price. Set
[`require_verified_catalog_price`](docs/index.md#catalog-spending-controls)
to true to block all ten order resources from making new purchases while
quotes are unavailable. Run [`make catalog-check`](contributing/acceptance-testing.md)
for a GET-only check of the ten forms. See the [per-product evidence](docs/guides/support.md#catalog-orders).

- [Self-managed Kubernetes](docs/resources/kubernetes_order.md) and
  [MTN Container Engine](docs/resources/container_engine_order.md) use separate
  forms. Container Engine tracks the receipt only. Verify cluster readiness,
  access and cleanup separately.
- [NFS and SMB discovery](docs/guides/file-storage.md) reads file share
  options. Omitting client IPs would allow all clients according to MTN.

- [RabbitMQ](docs/resources/rabbitmq_order.md) and
  [Kafka](docs/resources/kafka_order.md) are billable order previews.
  Both track inventory receipts only. Check service readiness separately
  and remove infrastructure through MTN Cloud. RabbitMQ supports one node.
  Kafka requires a security group and at least 100 GB of root storage.
  MTN adds a 60 GB data disk.

- [MongoDB](docs/resources/mongodb_order.md) requires authentication, TLS
  and explicit client prefixes. [Managed databases](docs/resources/managed_database_order.md)
  track MySQL or PostgreSQL application membership. Forgetting an application
  leaves its infrastructure running and billable.

- Preview orders for [Boost Cache](docs/resources/boost_cache_order.md),
  [MySQL](docs/resources/mysql_order.md), [PostgreSQL](docs/resources/postgresql_order.md)
  and [MariaDB](docs/resources/mariadb_order.md). Use a runner environment
  variable or a write-only password with Terraform 1.11+. A running VM
  does not confirm that a database or cache accepts connections.
- Destroy is blocked by default. Apply `allow_forget = true` to leave the
  service running and billable, or separately confirm the original VM with
  `delete_instance_id` for permanent removal where creation evidence permits.
  Imported receipts cannot authorize VM deletion.
- [List applications](docs/data-sources/apps.md) or
  [inspect one](docs/data-sources/app.md) by application ID or a verified
  workflow link. Supply known member IDs to detect additions and removals.
  A matching name alone never identifies an application's owner.
- [Browse products](docs/data-sources/catalog_items.md), [inspect a product's inputs](docs/data-sources/catalog_item.md)
  and [look up field choices](docs/data-sources/catalog_options.md). Keep secrets
  out of `form_values`. They would appear in request URLs and Terraform state.
- [List existing orders](docs/data-sources/catalog_orders.md) or [check one inventory item](docs/data-sources/catalog_order.md)
  by its inventory ID. An `ORDERED` status alone does not confirm workflow success.

These data sources are read-only. [Network peering](docs/resources/network_peering.md)
submits orders internally when you apply changes. If an order times out,
check **Catalog > Inventory** and router membership before retrying.

### Compute and networking

- [Review a project](examples/project-inventory) with read-only credentials.
  Match VMs to networks and flag reported public addresses.
- [Run an integration test](examples/temporary-vm) on a VM that shuts down
  after one day and expires after two. Clean up sooner when the test ends.
- [Put two API servers behind an existing gateway](examples/private-api).
  Select separate placements and allow TCP 443 from the gateway's private IP.
- [Build a three-tier network](examples/three-tier-application) with separate
  web, application and database subnets behind an internal router.
- [Connect two networks to shared services](examples/shared-services-network)
  with a dedicated hub router and two spokes.

### Automation and recovery

- [Rehearse a restore](examples/disaster-recovery-drill) on a separate network.
  Start a stopped VM, check recovered data and record the recovery time.
- [Prepare a Linux worker at provisioning time](examples/automated-provisioning)
  with a task that creates sample input on the new VM.
- [Schedule a batch report](examples/scheduled-batch-processing) on that worker
  or an existing VM. Test it manually before enabling the daily job.
- [Monitor an HTTPS endpoint](examples/resources/mtncloud_monitoring_check/resource.tf)
  with a recurring availability check.

Use a build from this checkout for the multi-resource examples. Version
0.2.16 lacks project inventory data sources and instance `network_id` support.

## AI coding assistants

The [MTN Cloud Terraform skill](skills/mtncloud-terraform/SKILL.md) helps
agents write and review HCL for `mahveotm/mtncloud`. It includes guidance on
project selection, VM recovery, budgets and storage, plus two example modules.
The [monitoring example](skills/mtncloud-terraform/assets/monitoring/main.tf)
works with v0.2.16. The [web VM example](skills/mtncloud-terraform/assets/web/main.tf)
requires a build with `mtncloud_networks`, `mtncloud_plans` and instance
`network_id`. These are absent from v0.2.16.

For [Codex](https://developers.openai.com/codex/skills/), run these commands
from this checkout to install the skill in a Terraform project. Replace the
example path with your project root.

```sh
project=/path/to/terraform-project
mkdir -p "$project/.agents/skills"
cp -R skills/mtncloud-terraform "$project/.agents/skills/"
```

For other agents that support skills, copy the entire `mtncloud-terraform`
directory into their skills location. Try this prompt in the target project.

> Use $mtncloud-terraform to review my VM configuration. Check the installed
> provider version, project, network and firewall rules. Flag any replacement
> risks. Do not apply changes.

## Basic VM example

Use a build with instance `network_id` support. Replace the example network ID
and administrator address before deploying. For SSH, `destination_port_range`
selects the server port. Leave `port_range` unset so the client can choose its
source port. Check the default security group for broader access too.
New enabled rules require access to MTN’s Security Groups catalog workflow.
A numeric rule ID alone does not prove that traffic is allowed. For existing
rules, [review the replacement steps](docs/resources/security_group_rule.md#correcting-an-existing-rule).

```hcl
terraform {
  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = "~> 0.6.4"
    }
  }
}

provider "mtncloud" {
  # Set MTN_CLOUD_TOKEN in the environment.
  group         = "MTNNG_CLOUD_AZ_1"
  resource_pool = "my-project"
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
  labels         = ["terraform", "web"]
}
```

## Authentication

Token authentication:

```hcl
provider "mtncloud" {
  token = var.mtncloud_token
}
```

Username/password authentication:

```hcl
provider "mtncloud" {
  username = var.mtncloud_username
  password = var.mtncloud_password
}
```

Supported environment variables:

- `MTN_CLOUD_URL`
- `MTN_CLOUD_TOKEN`
- `MTN_CLOUD_TOKEN_FILE` (provider `token_file`). Supply a trusted file containing one token. Replace it atomically before expiry. The provider reloads on HTTP 401 and retries once with a changed token. Password login also renews on 401. Static tokens do not renew. Use only one method.
- `MTN_CLOUD_USERNAME`
- `MTN_CLOUD_PASSWORD`
- `MTN_CLOUD_TIMEOUT`
- `MTN_CLOUD_VERIFY_SSL`

### Troubleshooting HTTP 403

Use the method and endpoint in the diagnostic to identify the denied operation.
An API denial suggests checking the token scope, account role and project access.
A firewall block may include a support reference to share with MTN Cloud.
If the response is inconclusive, check proxy and IP access policies. A 403 alone
does not establish a geographic restriction. The provider omits query strings
and raw denial bodies from these diagnostics.

### Boolean responses

MTN may return a flag as a JSON boolean, a numeric 1 or 0, or a string such as
`"on"`, `"off"`, `"yes"`, `"no"`, `"true"`, `"false"`, `"1"` or `"0"`.
The provider accepts mixed case and surrounding whitespace in these strings.
An unrecognized value raises a decoding error. If MTN explicitly reports
failure, Terraform reports the refusal even when the HTTP status is 200.

## Local Development

Start with the [contributor guide](CONTRIBUTING.md) for setup, local checks,
live testing and release instructions.

Building from source requires Go 1.26.12 or later. Run `make examples`
with Terraform installed to validate the standalone examples against
your checkout without applying them.

```bash
make test
make examples
make build
make install-local
```

`make install-local` installs the local binary under the development
version `0.1.0`. Use this constraint only in your local test configuration.

```hcl
terraform {
  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = "0.1.0"
    }
  }
}
```

## Router gateways

External router gateways can be discovered by name with
`mtncloud_external_network`, or listed with `mtncloud_external_networks`. See the
[router example](examples/resources/mtncloud_router/README.md) for the complete
workflow using existing networks.

## Import

```bash
terraform import mtncloud_instance.web 123
terraform import mtncloud_network.app 99
terraform import mtncloud_security_group.web 42
terraform import mtncloud_security_group_rule.ssh 42:99
terraform import mtncloud_storage_bucket.archive 7
terraform import mtncloud_archive_bucket.vault 12
```

## License

Licensed under the [Mozilla Public License 2.0](LICENSE).
