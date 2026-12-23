---
page_title: "mtncloud_mariadb_order Resource - mtncloud"
subcategory: "Service Catalog"
description: |-
  Submits and tracks a billable standalone MariaDB catalog order. Inputs are immutable. Workflow success does not verify database readiness. Destroy requires explicit retention or confirmation of the original VM ID.
---

# mtncloud_mariadb_order (Resource)

Submits and tracks a billable standalone MariaDB catalog order. Inputs are immutable. Workflow success does not verify database readiness. Destroy requires explicit retention or confirmation of the original VM ID.

> **Catalog preview.** Live provisioning, MariaDB connectivity and removal
> remain unverified. This resource targets standalone MariaDB (`MariaDB2378`).
> The managed database service (`MDBS001`) is a separate product.

## Example Usage

```terraform
# Supply MTN_CLOUD_MARIADB_PASSWORD_ORDERS securely to the Terraform runner.
# Verify version, sizing, client networks and cost before applying.
variable "group" { type = string }
variable "project" { type = string }
variable "network_id" { type = number }
variable "mariadb_plan" { type = string }

resource "mtncloud_mariadb_order" "orders" {
  name                  = "orders-db"
  group                 = var.group
  resource_pool         = var.project
  network_id            = var.network_id
  plan                  = var.mariadb_plan
  root_volume_size_gb   = 40
  mariadb_version       = "11.8 (Recommended)"
  database_name         = "orders"
  database_user         = "orders_app"
  database_password_env = "MTN_CLOUD_MARIADB_PASSWORD_ORDERS"
  allowed_cidrs         = ["10.60.50.0/24"]
  require_ssl           = true
}

output "mariadb_inventory_id" {
  value = mtncloud_mariadb_order.orders.id
}
```

## Lifecycle

Order inputs are immutable. Check the [catalog receipt](../data-sources/catalog_order.md) before placing another order. Applying
`allow_forget = true` permits Terraform to stop tracking the order while the service
remains billable. Imported receipts cannot authorize VM deletion.

## Before applying

Check `plan` and `mariadbVersion` with `mtncloud_catalog_options` using
`item_code = "MariaDB2378"` in the target project and group. Choose an explicit
version from the current choices. Confirm the price, capacity and retention
policy in MTN Cloud.

Choose one primary network and restrict client access to the smallest
necessary prefixes. Review the project default security group and any
additional rules separately. The order does not request a floating IP.
From an allowed client, use the MariaDB client with certificate verification.
Run `SELECT VERSION(), CURRENT_USER();` to check the server and account.
Check that `SHOW SESSION STATUS LIKE 'Ssl_cipher';` reports a cipher.

If you request a user, inject the password through a secret manager during
plan and apply. The password stays outside Terraform state. Changing the
runner secret does not rotate a database password. Grant ownership only
when the initial user should own the named database.

With Terraform 1.11 or later you can use `database_password_wo` instead of
`database_password_env`. Pass an ephemeral, sensitive variable and omit the
environment argument. The write-only value is used for creation and excluded
from plans and state. Changing the password input does not rotate credentials.

## Verifying delivery

`execution_status` preserves MTN's raw workflow status. A completed task can
still report a rejected request. Check `provisioning_status` for the provider's
assessment. A rejection is `failed` even if MTN reports `success`. Missing
execution details or ambiguous VM references leave the result `unverified`.

Creation waits for a running VM identified by the workflow. The provider
checks the VM's network and project and compares the requested name and
network when known. A pending VM can appear after workflow completion.
If verification fails, the order ID stays in state for reconciliation.
Import and refresh report warnings without submitting a new order.
A `running` VM does not establish service connectivity or grant deletion rights.

## Recovery and retention

A failed create can leave a tainted receipt. Terraform may then plan a
replacement. With the default destroy-first ordering, the retention guard
blocks replacement during apply. Avoid `create_before_destroy` because it
can submit a second billable order before that guard runs. Reconcile the
receipt and any partial resources before applying again.

Terraform waits up to 30 minutes for workflow and VM verification. Check **Catalog > Inventory**
and the execution status even if MTN reports `ORDERED`. On failure or timeout,
check for partial resources before retrying. A refresh can warn about a
failed order even when the plan shows no changes. A missing receipt or an
unreadable order blocks automatic recovery to avoid duplicate billing.

If the ID is `unconfirmed`, back up state and reconcile the binding manually
using the verified inventory item ID. Check the outcome before clearing any
taint. Never resubmit while a previous order may still be active.

To stop tracking, apply `allow_forget = true` on the existing order before
removing its block. **The database and disks remain billable.** Back up
your data and arrange removal directly with MTN. Verify retained disks,
snapshots and backups separately.

## Optional VM removal

Only a new order with a verified creation link can remove its VM. Back up
the data, check that `creation_instance_id` still matches `instance_id`, and
apply that numeric ID as `delete_instance_id` in a separate change with
`allow_forget = false`. Destroy permanently removes that VM and can remove
its disks. Terraform retains the inventory receipt in MTN. Check remaining
backups and charges separately. Imports and older orders cannot enable deletion.

<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `allowed_cidrs` (Set of String) Client IPv4 network prefixes. Use /32 for one host. Prefixes with host bits and /0 are rejected.
- `mariadb_version` (String) Exact MariaDB version label or value from the standalone catalog form.
- `name` (String) Service name submitted to MTN.
- `network_id` (Number) Primary private network in this project.
- `plan` (String) Exact plan label or value from the project's catalog choices.
- `resource_pool` (String) Project name, ID or pool code.
- `root_volume_size_gb` (Number) Root volume size in GiB.

### Optional

> **NOTE**: [Write-only arguments](https://developer.hashicorp.com/terraform/language/resources/ephemeral#write-only-arguments) are supported in Terraform 1.11 and later.

- `allow_forget` (Boolean) Defaults to `false`. Set to `true` in a separate apply before destroying the Terraform resource to stop tracking the order. The service remains billable.
- `auto_security_updates` (Boolean) Enable automatic security updates. Defaults to false.
- `cloud_id` (Number) Cloud ID when placement is ambiguous.
- `data_volume_sizes_gb` (List of Number) Additional disk sizes in GiB, in attachment order.
- `database_name` (String) Initial database to create.
- `database_password_env` (String) Password variable name for database_user. Defaults to MTN_CLOUD_MARIADB_PASSWORD when a user is requested. Only the variable name is stored.
- `database_password_wo` (String, Sensitive, [Write-only](https://developer.hashicorp.com/terraform/language/resources/ephemeral#write-only-arguments)) Creation-only password for Terraform 1.11+. Conflicts with database_password_env. Use an ephemeral variable. Terraform omits this argument from plan and state. Changes do not rotate credentials.
- `database_user` (String) Initial database user. Provide database_password_wo or a password in the runner environment.
- `delete_instance_id` (Number) Apply the verified `creation_instance_id` separately to authorize permanent VM and disk deletion on destroy. MTN Cloud retains the receipt. Conflicts with `allow_forget = true`.
- `group` (String) Placement group name. Defaults to the provider group.
- `password_expiry_days` (Number) Password lifetime in days. Omit to use MTN's default. Zero is forwarded explicitly.
- `require_ssl` (Boolean) Request encrypted MariaDB connections. Defaults to true.
- `security_groups` (Set of String) Additional project security group names. The project default is retained.
- `use_host_ssl` (Boolean) Ask MTN to mark the client CIDRs as hostssl. Defaults to false.
- `user_owns_database` (Boolean) Make the initial user the database owner. Requires database_name and database_user. Defaults to false.

### Read-Only

- `catalog_item_id` (Number) Product ID resolved from MariaDB2378.
- `creation_execution_id` (Number) Workflow pinned at verified creation. Imported and legacy orders cannot authorize VM deletion.
- `creation_instance_id` (Number) VM pinned at verified creation with a structured execution link.
- `execution_status` (String) Raw MTN workflow status. A successful workflow can contain a rejected request.
- `id` (String) Catalog inventory item ID, distinct from the product ID.
- `instance_id` (Number) VM verified running at creation or refresh. Null if unverified.
- `order_status` (String) Inventory status. ORDERED alone does not indicate completion.
- `provisioning_status` (String) Provider verification result (`pending`, `failed`, `unverified` or `running`). A `running` result confirms a linked VM. Verify service connectivity separately.

## Import

Use the numeric inventory item ID. If MTN hides all product codes, import
requires a unique recognized product name and a matching inventory product
ID. New orders always require a live product code. Terraform checks the product and reads
workflow status. Review the configuration against the original order.
The first apply records those inputs locally without resubmitting them
because inventory does not expose the original form.

```shell
# Replace 12345 with the standalone MariaDB inventory item ID.
terraform import mtncloud_mariadb_order.orders 12345
```
