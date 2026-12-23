# Budgets, monitoring and storage

## Budget requests

`mtncloud_budget` covers a calendar year. Use one cost for `year`, four for `quarter`, or twelve for `month`. For example, a uniform monthly budget of 50,000 account currency units for 2026 uses this resource.

```hcl
resource "mtncloud_budget" "monthly" {
  name     = "monthly-2026"
  scope    = "account"
  year     = "2026"
  interval = "month"
  costs    = [for month in range(12) : 50000]
}
```

The account budget covers the whole account. Verify its read-only `currency` before interpreting amounts. The provider cannot convert currencies. A budget alone does not establish automatic shutdown or a hard spending limit. Check [pricing and available allowance](pricing.md) separately before deploying billable resources.

## Monitoring

The [monitoring template](../assets/monitoring/main.tf) creates a new contact. For an existing recipient, use the `mtncloud_contact` data source and reference its numeric ID instead. Verify the recipient and endpoint before deployment.

- `mtncloud_monitoring_check` takes `check_interval` in milliseconds. Use `jsonencode` for type-specific config. The check type is immutable and config is not read back.
- Use `mtncloud_monitoring_group` to roll up multiple checks. Choose `min_happy` based on the required number of healthy checks.
- Scope `mtncloud_monitoring_alert` to the requested check IDs. Use `all_checks = true` only for an account-wide request. Verify delivery separately from Terraform success.

## Object storage

`mtncloud_storage_bucket` registers an S3-compatible store. Distinguish its MTN display name (`name`) from the S3 bucket (`bucket_name`). Set `create_bucket = false` when only registering an existing bucket. Confirm endpoint and retention settings before introducing automatic deletion.

For a private archive backed by that store, set `mtncloud_archive_bucket.storage_provider` to the store's **name**, for example `mtncloud_storage_bucket.store.name`. Changing the backing store replaces the archive resource.

Deleting a registration leaves the backing bucket and contents in place. Supply both keys after import. With Terraform 1.11 or later, use ephemeral variables for `access_key_wo` and `secret_key_wo`. Increase both matching `_wo_version` arguments on every update, including metadata changes. Legacy sensitive inputs persist in state.

Use `mtncloud_mos_bucket` and `mtncloud_mos_object` for direct MTN Object Storage management. Verify `MTN_MOS_ENDPOINT` and check `mtncloud_mos_access`. Reserve each managed key for one writer. Apply `exclusive_writer = true` before changing or deleting an existing object.
