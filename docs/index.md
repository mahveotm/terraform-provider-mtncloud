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

For application integration, scripting, and operational automation,
see the [MTN Cloud Python SDK](https://github.com/mahveotm/mtn-cloud-python).

Before a production deployment, review the [deployment checklist](guides/getting-started#production-checklist)
and [support levels](guides/support#support-levels) for the operations
you intend to use.

## First plan

Save the example as `main.tf` in an empty directory. It lists the groups
your account can see. The version constraint selects v0.6.4 or a later
v0.6 patch.

```terraform
terraform {
  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = "~> 0.6.4"
    }
  }
}

provider "mtncloud" {}

data "mtncloud_groups" "visible" {}

output "groups_by_id" {
  value = { for group in data.mtncloud_groups.visible.groups : group.id => group.name }
}
```

Save one bearer token in a file readable only by your account. Replace
the example path, then run these commands in the same directory.

```sh
unset MTN_CLOUD_TOKEN MTN_CLOUD_USERNAME MTN_CLOUD_PASSWORD
export MTN_CLOUD_TOKEN_FILE=/absolute/path/to/mtn-token
terraform init
terraform validate
terraform plan
```

Expect a `groups_by_id` output mapping IDs to names and no managed resource
changes. Check the IDs against your tenant before choosing a project.
See [authentication options](guides/getting-started) for other sign-in
methods and [provider arguments](#schema) for default settings.

## Deployment tutorials

Choose one exercise. Each uses its own Terraform state. Start from a
[repository checkout](https://github.com/mahveotm/terraform-provider-mtncloud)
and use a test project for billable resources. The first four tutorials
work with v0.6.4. Production readiness requires the development build.

| Tutorial | Infrastructure | What you will verify |
|---|---|---|
| [Connect three private tiers](guides/private-networking) | Three VMs and an internal router | Test allowed and blocked TCP paths |
| [Balance private HTTP traffic](guides/private-load-balancing) | A load balancer and two existing backends | Check both responses and rehearse a backend outage |
| [Adopt an existing VM](guides/adoption) | One existing VM | Import settings, change a description and release management |
| [Restore a backup](guides/backup-recovery) | One standby VM and a private network | Verify recovered orders and measure data loss and downtime |
| [Review production readiness](guides/production-readiness) | An existing VM and signed recovery records | Block promotion if exposure or recovery checks fail |

## Choose a guide

| Task | Guide |
|---|---|
| Adopt a VM without managing its deletion | [Import existing infrastructure](guides/adoption) |
| Choose a project, network and subnet | [Network discovery](guides/networking) |
| Work with storage | [Object storage](guides/mos), [block storage](guides/block-storage) or [file share discovery](guides/file-storage) |
| Review invoices or block new provisioning at a spending threshold | [Billing and spending controls](guides/billing) |
| Check recovery points or roll back a VM | [Backup and recovery](guides/snapshot-recovery) |
| Resolve an interrupted operation | [Recovery and troubleshooting](guides/recovery) |
| Check deletion rules and test coverage | [Lifecycle and verification matrix](guides/support) |
| Evaluate a provider upgrade | [Upgrading from v0.6.4](guides/upgrading) |

The catalog price control, read-only security reviews and VM recovery
checks described in this documentation are unavailable in v0.6.4.
Check the provider version in `.terraform.lock.hcl` before using them.

## Catalog spending controls

A successful plan checks form inputs. It cannot confirm a price or the
remaining allowance under MTN's price policy. The provider warns before a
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

These settings are optional. For identity checks alone, set `expected_tenant_id`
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
editor approve their own changes. The provider checks the digest and expiry
before requests. It does not validate a digital signature. Keep the file
available at plan, apply, refresh, import and destroy. Renew it before expiry.

Example policy with illustrative IDs and an external location evidence reference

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
  plus credential-store and Cypher secret writes. Other writes, including
  catalog orders and router creation, are blocked. Some lookups that run
  tasks, including load balancer discovery, also require blocked POST requests.
  Use identity-only checks when placement restrictions are inappropriate.
- Schedule `mtncloud_placement_review` with the selected project IDs. Require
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
- `availability_zone` (String) Default availability zone used by instances that omit `availability_zone`. May also be set with MTN_CLOUD_AVAILABILITY_ZONE.
- `cloud_id` (Number) Default cloud ID for network lookup, catalog options and group-scoped discovery.
- `default_labels` (List of String) Labels added to every resource that supports labels. Merged (union) with resource-level `labels`.
- `default_tags` (Map of String) Tags applied to every resource that supports tags. Resource-level `tags` override these per key.
- `expected_tenant_id` (Number) Require this tenant account ID on initial authentication and every token renewal. Must match the placement policy tenant when both are set. Requires verified HTTPS.
- `group` (String) Default group/site name used by resources that omit `group`. May also be set with MTN_CLOUD_GROUP.
- `insecure` (Boolean) Disable TLS certificate verification. MTN_CLOUD_VERIFY_SSL=false also enables this.
- `monthly_spending_limit` (Attributes) Opt in to blocking new infrastructure when current UTC month account charges reach this threshold. Requires expected_tenant_id or a tenant placement policy. Missing, ambiguous, wrong-currency or stale cost evidence blocks provisioning. Estimates can lag and concurrent creates can exceed the limit. See the billing guide for scope. (see [below for nested schema](#nestedatt--monthly_spending_limit))
- `password` (String, Sensitive) MTN Cloud password for password authentication. May also be set with MTN_CLOUD_PASSWORD.
- `placement_policy_file` (String) Path to the approved JSON placement policy on the Terraform runner. Restricts the console, tenant and permitted placements. Requires verified HTTPS and placement_policy_sha256.
- `placement_policy_sha256` (String) Trusted SHA-256 digest of the exact placement policy file bytes, as 64 hexadecimal characters. Supply this independently of the file.
- `project` (String) Alias for resource_pool. Configure only one.
- `require_verified_catalog_price` (Boolean) Block new `*_order` resources unless the provider can verify the order price. No supported quote is currently available, so true blocks all such purchases. Defaults to false. Existing receipts, discovery and other resource types are unaffected.
- `resource_pool` (String) Default resource pool name/code used by instances that omit `resource_pool`. May also be set with MTN_CLOUD_RESOURCE_POOL.
- `timeout` (Number) HTTP request timeout in seconds. May also be set with MTN_CLOUD_TIMEOUT.
- `token` (String, Sensitive) MTN Cloud API token. May also be set with MTN_CLOUD_TOKEN.
- `token_file` (String) Path to a file containing one bearer token. Re-read once on HTTP 401. May also be set with MTN_CLOUD_TOKEN_FILE.
- `url` (String) MTN Cloud console URL. May also be set with MTN_CLOUD_URL.
- `username` (String) MTN Cloud username for password authentication. May also be set with MTN_CLOUD_USERNAME.

<a id="nestedatt--monthly_spending_limit"></a>
### Nested Schema for `monthly_spending_limit`

Required:

- `amount` (String) Nonnegative decimal string with up to six fractional digits. Zero blocks all covered creates.
- `currency` (String) Three-letter uppercase currency of the account invoice, for example NGN. No conversion is performed.
