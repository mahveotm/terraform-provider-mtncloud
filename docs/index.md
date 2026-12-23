---
page_title: "mtncloud Provider"
subcategory: ""
description: |-
  Manage MTN Cloud VMs, networks, storage and service orders. Start with a read-only inventory plan.
---

# mtncloud Provider

Use `mahveotm/mtncloud` to inspect existing infrastructure, import resources
and manage services in MTN Cloud. This is a community provider independent
of MTN Nigeria.

## First plan

Use Terraform CLI 1.5 or later for this example. [Get a token](guides/getting-started.md)
with permission to list groups. Store it in a file readable only by your
account, outside the project. Save the following as `main.tf` in an empty
directory.

```terraform
terraform {
  required_version = ">= 1.5"

  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = "~> 0.6.5"
    }
  }
}

provider "mtncloud" {}

data "mtncloud_groups" "visible" {}

output "groups_by_id" {
  value = { for group in data.mtncloud_groups.visible.groups : group.id => group.name }
}
```

Check `MTN_CLOUD_URL` before sending credentials. Leave it unset to use
`https://console.cloud.mtn.ng`. Replace the token file path and run these
commands in the same directory.

```sh
unset MTN_CLOUD_TOKEN MTN_CLOUD_USERNAME MTN_CLOUD_PASSWORD MTN_CLOUD_VERIFY_SSL
export MTN_CLOUD_TOKEN_FILE=/absolute/path/to/mtn-token
terraform init
terraform validate
terraform plan
```

The plan should show `groups_by_id` with no managed resource changes.
Follow [Getting started](guides/getting-started.md) to check the result
and create your first monitoring group.

## Versions and resource types

The first plan selects the published v0.6 series. Check `.terraform.lock.hcl`
for the installed version. The [billing data sources and monthly spending limit](guides/billing.md),
archive `storage_provider_id` and security group rule `cloud_synced` are
absent from v0.6.5. Review the [CLI requirements](guides/getting-started.md)
and [upgrade steps](guides/upgrading.md) before using a newer build.

- **Data sources** read existing objects. Start with [groups](data-sources/groups.md),
  then choose a [project](data-sources/project.md) and a [network](data-sources/network.md).
- **Resources** give Terraform lifecycle control. Review [what removal does](guides/support.md)
  before importing an object or applying a replacement.
- **Ephemeral resources** provide temporary values such as a
  [Cypher secret](ephemeral-resources/cypher_secret.md) or
  [Kubernetes configuration](ephemeral-resources/kubeconfig.md).
- **Actions** perform an explicit operation. Review the prerequisites for a
  [snapshot rollback](actions/restore_snapshot.md) or a
  [Kubernetes change](actions/kubernetes_change.md) before invoking one.

### Reading a schema

Supply every **Required** argument. **Optional** arguments may have defaults
or become necessary when another option is set. Check the description for
those conditions. Terraform populates **Read-Only** attributes, such as a
new object's ID. Reference them in expressions instead of assigning them.

Protect plans and state even when Terraform marks values as sensitive.
For secrets that must stay out of state, check for a
[write-only argument](#credentials-without-persisted-secret-values).

## Deployment tutorials

Choose one exercise. Each uses its own Terraform state. Start from a
[repository checkout](https://github.com/mahveotm/terraform-provider-mtncloud)
and use a test project for billable resources. Review the [deployment checklist](guides/getting-started.md)
and [support levels](guides/support.md) before production use.

| Tutorial | Infrastructure | What you will verify |
|---|---|---|
| [Connect three private tiers](guides/private-networking.md) | Three VMs and an internal router | Test allowed and blocked TCP paths |
| [Balance private HTTP traffic](guides/private-load-balancing.md) | A load balancer and two existing backends | Check both responses and rehearse a backend outage |
| [Adopt an existing VM](guides/adoption.md) | One existing VM | Import settings, change a description and release management |
| [Restore a backup](guides/backup-recovery.md) | One standby VM and a private network | Verify recovered orders and measure data loss and downtime |
| [Review production readiness](guides/production-readiness.md) | An existing VM and signed recovery records | Block promotion if exposure or recovery checks fail |

## Choose a guide

| Task | Guide |
|---|---|
| Adopt a VM without managing its deletion | [Import existing infrastructure](guides/adoption.md) |
| Choose a project, network and subnet | [Network discovery](guides/networking.md) |
| Work with storage | [Object storage](guides/mos.md), [block storage](guides/block-storage.md) or [file share discovery](guides/file-storage.md) |
| Review invoices or block new provisioning at a spending threshold | [Billing and spending controls](guides/billing.md) |
| Check recovery points or roll back a VM | [Backup and recovery](guides/snapshot-recovery.md) |
| Resolve an interrupted operation | [Recovery and troubleshooting](guides/recovery.md) |
| Check deletion rules and test coverage | [Lifecycle and verification matrix](guides/support.md) |
| Evaluate a provider upgrade | [Upgrade checks](guides/upgrading.md) |

## Catalog spending controls

The provider can validate form inputs during planning when the required
values are known. A plan cannot confirm the price or the remaining
allowance under MTN Cloud's price policy. The provider warns before a
new `*_order` purchase. To prevent purchases without a verified quote,
configure the provider used by those resources.

```terraform
provider "mtncloud" {
  require_verified_catalog_price = true
}
```

No supported quote is currently available. Setting this option to true
therefore blocks **all new orders through the ten catalog order resources**.
It defaults to false. You can still inspect products, import and refresh
receipts, or manage existing orders. This option does not limit spending on
other resources or disable deletion. Keep placement and access controls
in place.

An amount above a price policy limit is the overage. It cannot establish
the total price or available balance. Check Catalog > Inventory and look
for partial resources before retrying a rejected order.

## Tenant and placement controls

Choose a group and project together. The provider's `cloud_id` filters
supported lookups. VM and network creation use the first cloud reported
for the group. Use a single-cloud group to avoid ambiguous placement.
See [network discovery](guides/networking.md) for project and subnet IDs.

For identity checks alone, set `expected_tenant_id`
or `allowed_principal_ids` and omit both policy arguments. The provider checks
the account and user via `/api/whoami` at sign-in and on token renewal.
An allowlist alone pins the first observed tenant for that session. Use an
explicit tenant ID to reject a wrong initial tenant. These checks require
an HTTPS console with certificate verification enabled.

```terraform
variable "approved_policy_sha256" {
  type = string
}

provider "mtncloud" {
  token_file              = "/run/secrets/mtn-token"
  expected_tenant_id      = 7001
  allowed_principal_ids   = [410]
  placement_policy_file   = "/run/approved/payments.json"
  placement_policy_sha256 = var.approved_policy_sha256
}
```

For placement enforcement, have a trusted runner verify the approval and
supply the SHA-256 digest of the exact file bytes independently of the
application. Deriving the digest from the same editable file would let an
editor approve their own changes. Use a regular file of at most 1 MiB.
The provider checks the digest and expiry before console API requests.
It does not validate a digital signature. Keep the file
available at plan, apply, refresh, import and destroy. Renew it before expiry.

The following policy uses example IDs and an external evidence reference.

```json
{
  "tenant_id": 7001,
  "console_origin": "https://console.cloud.mtn.ng",
  "expires_at": "2030-01-01T00:00:00Z",
  "placements": [{
    "project_id": 201,
    "group_id": 41,
    "cloud_id": 8,
    "network_ids": [301, 302],
    "network_cidrs": ["10.42.10.0/24"],
    "storage_origins": ["https://payments-storage.example.com"],
    "owner": "payments",
    "approval_id": "CHG-243",
    "evidence_ref": "inventory/approved-services/201"
  }]
}
```

Use one entry per project. Each requires positive group, cloud and project IDs,
an owner, approval ID and evidence reference. The three allowlists are optional.
Each network ID and HTTPS storage origin can belong to only one project.
The manifest tenant must match any explicit tenant ID.

- Existing networks require an approved ID or an exact canonical CIDR in that
  project. An explicit network ID takes precedence over a CIDR in another project.
  A CIDR also permits new networks with that exact prefix. Omit
  `network_cidrs` for ID-only approval. Changing an existing CIDR is blocked.
- New instances and networks require a group with one unambiguous cloud.
  Every VM interface must resolve to an approved network in the VM's project.
  Keep `wait_for_ready = true`. The policy blocks floating IP requests,
  external network selection, provisioning workflows and automatic backups.
  For new VMs the provider sends `createBackup = false`. Arrange and verify
  backup coverage separately before moving workloads into production.
- Each approved storage origin maps one endpoint to one workload project.
  A missing endpoint or a known `storage_server` override blocks verification.
  The API may omit historical overrides. Verify imported registrations separately.
- This mode permits checked instance, network and storage registration operations
  plus credential-store and Cypher secret writes. Other console API writes,
  including catalog orders and router creation, are blocked. Some lookups that run
  tasks, including load balancer discovery, also require blocked POST requests.
  Use identity-only checks when placement restrictions are inappropriate.
- The policy governs console storage registrations. Direct [MOS bucket
  and object requests](guides/mos.md) use separate S3 credentials and
  endpoint checks. Restrict access through the storage account as well.
- Run `mtncloud_placement_review` with the selected project IDs. Require
  both `complete` and an empty `exceptions` list. The review needs tenant-wide
  list and detail permissions and includes visible unmanaged resources. It
  cannot detect objects hidden from the principal or prove where data, backups,
  replicas or logs reside. Confirm physical locations with the service operator.

## Read-only security reviews

Use verified HTTPS and a principal scoped to the intended tenant. Each review
checks the authenticated account and keeps the same principal across token
renewals. Use Terraform postconditions to require `complete` **and** no findings.
Protect state and plans containing identifiers, network ranges and grants.

- `mtncloud_instance_exposure` checks all visible attached groups, including the
  project default, against separate ingress and egress allowlists. An unresolved
  group reference or an empty rule list prevents a complete result. Test actual
  network reachability separately.
- `mtncloud_access_review` checks visible users for incompatible assignments and
  exact combinations of effective feature grants. Supply `expected_user_ids`
  from an independent roster to detect hidden or missing users.
- `mtncloud_privileged_activity` compares visible events in a closed interval
  with external approvals. Use smaller windows if the review reaches 1,000
  events or the 20-page limit. The feed does not establish the tenant of each
  event or the actor's privileges at the time.

## Credentials without persisted secret values

With Terraform 1.11+, pass an ephemeral `mtncloud_cypher_secret` value directly
to `password_wo`, `api_key_wo`, `client_secret_wo` or `secret_key_wo` on
`mtncloud_credential`. Supply its matching positive `_wo_version`. Use a
version-specific key so that plan and apply resolve the intended value. Avoid
literal secrets, ordinary variables and the stateful Cypher data source.

Changing only the upstream secret produces no credential update. Increase
the version for each update, including metadata edits, because an omitted
password on PUT has no verified preservation guarantee. Changing the version
writes the credential store. Rotate the upstream account separately and
test consumers before retiring the old secret.

To migrate, replace the legacy secret argument with its write-only pair and
a newly rotated value. The credential ID stays the same. Imported credentials
have no version history. Set an initial version to write the intended secret.
Protect historical state, backups and saved migration plans that may still
contain the old secret. The managed Cypher resource and ordinary Cypher data source still
store secret values in Terraform state.

## More examples

For scripting outside Terraform, see the [MTN Cloud Python SDK](https://github.com/mahveotm/mtn-cloud-python).

- [Inventory VM network attachments and public addresses](https://github.com/mahveotm/terraform-provider-mtncloud/tree/main/examples/project-inventory)
- [Create a temporary integration test VM](https://github.com/mahveotm/terraform-provider-mtncloud/tree/main/examples/temporary-vm)
- [Allow traffic from an existing gateway to two API servers](https://github.com/mahveotm/terraform-provider-mtncloud/tree/main/examples/private-api)
- [Connect web, application and database subnets with an internal router](https://github.com/mahveotm/terraform-provider-mtncloud/tree/main/examples/three-tier-application)
- [Connect two spokes to a shared services hub](https://github.com/mahveotm/terraform-provider-mtncloud/tree/main/examples/shared-services-network)
- [Rehearse a restore on a separate network](https://github.com/mahveotm/terraform-provider-mtncloud/tree/main/examples/disaster-recovery-drill)
- [Prepare a Linux worker with a provisioning workflow](https://github.com/mahveotm/terraform-provider-mtncloud/tree/main/examples/automated-provisioning)
- [Run a batch report manually and on a schedule](https://github.com/mahveotm/terraform-provider-mtncloud/tree/main/examples/scheduled-batch-processing)

<!-- schema generated by tfplugindocs -->
## Schema

### Optional

- `allowed_principal_ids` (List of Number) Allow only these MTN user IDs on initial authentication and every token renewal. Supply a nonempty list of unique positive IDs. Requires verified HTTPS.
- `availability_zone` (String) Default VM availability zone. Environment variable `MTN_CLOUD_AVAILABILITY_ZONE`.
- `cloud_id` (Number) Default cloud ID for network lookups, catalog options and supported inventory filters. Does not select the cloud for VM or network creation.
- `default_labels` (List of String) Labels merged with `labels` on instances, networks, tasks, workflows and jobs. Duplicate labels are removed.
- `default_tags` (Map of String) Default VM tags. Instance `tags` override matching keys.
- `expected_tenant_id` (Number) Require this tenant account ID on initial authentication and every token renewal. Must match the placement policy tenant when both are set. Requires verified HTTPS.
- `group` (String) Default group (site) name for resources and lookups that inherit it. Environment variable `MTN_CLOUD_GROUP`.
- `insecure` (Boolean) Disable TLS certificate verification. Defaults to false. Setting `MTN_CLOUD_VERIFY_SSL=false` disables verification even when `insecure` is false.
- `monthly_spending_limit` (Attributes) Block covered creates when account charges for the current UTC month reach the threshold or cannot be verified. Requires `expected_tenant_id` or a placement policy. Estimates can lag and concurrent creates can exceed the limit. See [billing and spending controls](guides/billing.md). (see [below for nested schema](#nestedatt--monthly_spending_limit))
- `password` (String, Sensitive) Password for `username`. Environment variable `MTN_CLOUD_PASSWORD`.
- `placement_policy_file` (String) Path to the approved JSON placement policy on the Terraform runner. Restricts the console, tenant and permitted placements. Requires verified HTTPS and placement_policy_sha256.
- `placement_policy_sha256` (String) Trusted SHA-256 digest of the exact placement policy file bytes, as 64 hexadecimal characters. Supply this independently of the file.
- `project` (String) Alias for `resource_pool`. Configure only one of these arguments.
- `require_verified_catalog_price` (Boolean) Block new `*_order` resources unless the provider can verify the order price. No supported quote is currently available, so true blocks all such purchases. Defaults to false. Existing receipts, discovery and other resource types are unaffected.
- `resource_pool` (String) Default project name or code for resources and lookups that inherit it. Set `group` as well for security group placement. Environment variable `MTN_CLOUD_RESOURCE_POOL`.
- `timeout` (Number) Timeout for one HTTP request in seconds (minimum 1, default 30). Environment variable `MTN_CLOUD_TIMEOUT`.
- `token` (String, Sensitive) API token without the `Bearer` prefix. Environment variable `MTN_CLOUD_TOKEN`.
- `token_file` (String) Path to a regular file (at most 64 KiB) containing one token without the `Bearer` prefix. For retryable requests, a 401 triggers one reread. Environment variable `MTN_CLOUD_TOKEN_FILE`.
- `url` (String) Final console URL without `/api`. Defaults to `https://console.cloud.mtn.ng`. Environment variable `MTN_CLOUD_URL`.
- `username` (String) Username for password authentication. Requires `password`. Environment variable `MTN_CLOUD_USERNAME`.

<a id="nestedatt--monthly_spending_limit"></a>
### Nested Schema for `monthly_spending_limit`

Required:

- `amount` (String) Nonnegative decimal string with up to 18 whole and six fractional digits. Omit leading zeros. Zero blocks all covered creates.
- `currency` (String) Three-letter uppercase currency of the account invoice, for example NGN. No conversion is performed.
