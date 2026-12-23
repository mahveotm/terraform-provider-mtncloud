---
page_title: "NFS and SMB discovery"
description: "Inspect file share forms and access options without placing an order."
---

# NFS and SMB discovery

Use the catalog data sources to inspect MTN File Storage. The provider
does not create, update, import or delete file shares. A catalog
receipt, block volume or object storage bucket cannot establish ownership
of a file share.

## Read the live forms

Start with the [provider configuration](getting-started.md). The example
requires access to both catalog products and their form definitions. If
your account cannot see the product codes, look up the product IDs in
[`mtncloud_catalog_items`](../data-sources/catalog_items.md) and use the
`id` and `item_id` selectors instead of `code` and `item_code`.

```terraform
data "mtncloud_catalog_item" "share" {
  for_each = toset(["nfs12", "smb12"])
  code     = each.key
}

data "mtncloud_catalog_options" "ip_mode" {
  for_each  = data.mtncloud_catalog_item.share
  item_code = each.key
  field     = "updateType"
  form_values = {
    updateOnly      = "on"
    updateClientIps = "on"
  }
}

output "client_access_options" {
  value = { for code, result in data.mtncloud_catalog_options.ip_mode : code => result.options }
}
```

Only pass non-secret choices in `form_values`. These values appear in URLs
and Terraform state. The example reads metadata without executing either
workflow.

## Interpreting the forms

These observations describe the forms in one tenant. Check your current
inputs and choices before using the console. Terraform omits default
values from [catalog item](../data-sources/catalog_item.md) results.

| Setting | Observed behavior |
|---|---|
| Product | NFS uses `nfs12` with eight named fields. SMB uses `smb12` with ten. Both are appliance workflows. |
| Export name | `volumeName` requires 3–64 ASCII letters, digits, underscores or hyphens. Neither form exposes a project selector or an immutable export ID. |
| Quota | `quotaSize` uses a byte-size widget. The observed default was 10,737,418,240 bytes (10 GiB). MTN labels the field in GB. No explicit minimum or maximum was visible. |
| Operations | `updateOnly` and `deleteOnly` default to false. Update mode exposes `updateQuota` and `updateClientIps`. SMB also exposes `updatePassword`. |
| Clients | `clientIps` expects comma-separated IPv4 addresses. The pattern does not enforce valid octet ranges. Use individual validated addresses. |
| Access changes | `updateClientIps` activates the required `updateType` selector. Append adds addresses, Replace overwrites the list and Allow All removes the restriction. |
| SMB password | MTN asks for a password on the first export or an explicit rotation. The form requires at least eight characters with uppercase, lowercase and a digit. |

**An empty client list allows all IPs according to MTN.** Review network
access before ordering. Changing an SMB password can interrupt existing
connections. Confirm which exports share credentials before any rotation.

The three update choices include literal single quotes in the returned
values, for example `'Append'`. The displayed default is `Append`. Resolve
choices dynamically and preserve the exact returned value. A successful
options read cannot confirm the payload that an update will accept.

## Verification limits

The read-only investigation found both enabled workflows and no matching
receipts in the visible catalog inventory. It did not establish how to
read an export, its current quota, mount address or client list. The
scope of name uniqueness and credentials remains unknown. Before using
a name for updates or deletion, establish an authoritative ownership
check, a recovery path and a way to verify removal. No mount, password
change or other provisioning operation was attempted.
