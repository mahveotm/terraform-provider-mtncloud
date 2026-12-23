---
page_title: "mtncloud_boost_cache_order Resource - mtncloud"
subcategory: "Service Catalog"
description: |-
  Submits and tracks a billable MTN Boost Cache (Valkey) catalog order. All order inputs are immutable. Workflow success does not verify cache connectivity. Destroy requires explicit retention or confirmation of the original VM ID.
---

# mtncloud_boost_cache_order (Resource)

Submits and tracks a billable MTN Boost Cache (Valkey) catalog order. All order inputs are immutable. Workflow success does not verify cache connectivity. Destroy requires explicit retention or confirmation of the original VM ID.

> **Preview.** MTN accepted a live order, then a price policy blocked
> provisioning. Successful delivery, connectivity and service removal remain
> unverified. Use a disposable project with a cleanup plan.

## Example Usage

```terraform
# Set MTN_CLOUD_BOOST_CACHE_PASSWORD securely on the Terraform runner.
# Verify plan, version and cost in the target project before applying.
variable "group" { type = string }
variable "project" { type = string }
variable "network_id" { type = number }
variable "cache_plan" { type = string }
variable "valkey_version" { type = string }

resource "mtncloud_boost_cache_order" "sessions" {
  name                = "sessions"
  group               = var.group
  resource_pool       = var.project
  network_id          = var.network_id
  plan                = var.cache_plan
  root_volume_size_gb = 20
  valkey_version      = var.valkey_version
  admin_username      = "cacheadmin"
}

output "cache_inventory_id" {
  value = mtncloud_boost_cache_order.sessions.id
}
```

## Lifecycle

Order inputs are immutable. Check the [catalog receipt](../data-sources/catalog_order.md) before placing another order. Applying
`allow_forget = true` permits Terraform to stop tracking the order while the service
remains billable. Imported receipts cannot authorize VM deletion.

## Before applying

Look up `plan` and `valkeyVersion` with `mtncloud_catalog_options` using
`item_code = "Valkey01"` and the same project and group. Choose a plan and
root disk appropriate for your workload. A listed plan does not guarantee
capacity or sufficient funds. Confirm the price and access rules in MTN Cloud.

Supply the password from a secret manager through the runner environment
during both plan and apply. Use a dedicated variable such as
`MTN_CLOUD_BOOST_CACHE_PASSWORD_SESSIONS` for each order. Terraform stores
the variable name. Keep the password available outside Terraform.

This initial form uses one root volume and one primary network. Review MTN's
default security groups before use. Terraform checks the live form again
before submitting and waits up to 30 minutes for workflow and VM verification.

With Terraform 1.11 or later you can use `admin_password_wo` instead of
`admin_password_env`. Pass an ephemeral, sensitive variable and omit the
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

The inventory item ID identifies the order. Verify the actual service,
connectivity and credentials separately. A missing inventory record can
reflect restricted access or history retention. Terraform keeps the binding
and reports the read failure.

MTN can report `ORDERED` even when `execution_status` is `error`.
A failed workflow raises an error during creation and a warning on refresh.
A no-change plan only means that the tracked order matches state. Check the
inventory and execution IDs in the diagnostic for partial resources. A
price-policy overage is the amount above the limit. Verify the full price
and remaining allowance separately before ordering again.

If creation times out, inspect **Catalog > Inventory** before retrying.
If Terraform marks the order as tainted, verify its ID and outcome before
clearing the taint. If the ID is `unconfirmed`, back up state and reconcile
the binding manually. Import a verified existing order. Never reorder
until you have ruled out a pending order and any partially created service.

To stop tracking, first apply `allow_forget = true` on the existing resource.
Then remove the block and review the plan. **The cache remains billable.**
Arrange service removal and verify any retained disks, backups or addresses
directly with MTN. Terraform never deletes infrastructure by matching a name.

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

- `admin_username` (String) Initial administrator username.
- `name` (String) Service name submitted to MTN.
- `network_id` (Number) Primary private network in this project.
- `plan` (String) Exact plan label or value from the project's catalog choices.
- `resource_pool` (String) Project name, ID or pool code.
- `root_volume_size_gb` (Number) Root volume size in GiB.
- `valkey_version` (String) Explicit Valkey version from the live catalog.

### Optional

> **NOTE**: [Write-only arguments](https://developer.hashicorp.com/terraform/language/resources/ephemeral#write-only-arguments) are supported in Terraform 1.11 and later.

- `admin_password_env` (String) Name of the password environment variable. Defaults to MTN_CLOUD_BOOST_CACHE_PASSWORD. Only the variable name is stored. Changing its contents does not rotate credentials.
- `admin_password_wo` (String, Sensitive, [Write-only](https://developer.hashicorp.com/terraform/language/resources/ephemeral#write-only-arguments)) Creation-only password for Terraform 1.11+. Conflicts with admin_password_env. Use an ephemeral variable. Terraform omits this argument from plan and state. Changes do not rotate credentials.
- `allow_forget` (Boolean) Defaults to `false`. Set to `true` in a separate apply before destroying the Terraform resource to stop tracking the order. The service remains billable.
- `cloud_id` (Number) Cloud ID when placement is ambiguous.
- `delete_instance_id` (Number) Apply the verified `creation_instance_id` separately to authorize permanent VM and disk deletion on destroy. MTN Cloud retains the receipt. Conflicts with `allow_forget = true`.
- `group` (String) Placement group name. Defaults to the provider group.

### Read-Only

- `catalog_item_id` (Number) Product ID resolved from Valkey01.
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
ID. New orders always require a live product code. Terraform checks the catalog product
and reads workflow status. The first apply records your supplied order
inputs locally because order history cannot verify them. Review them
against the original order before applying.

```shell
# Replace 12345 with the Boost Cache inventory item ID.
terraform import mtncloud_boost_cache_order.sessions 12345
```
