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

Verify the account currency before promising a naira amount. The provider reads `currency` from the account. It cannot set or convert it. Confirm scope separately from VM placement. The account example covers the whole account. A budget alone does not establish automatic shutdown or a hard spending limit. Check [pricing and available allowance](pricing.md) separately before deploying billable resources.

## Monitoring

The [monitoring template](../assets/monitoring/main.tf) creates a new contact. For an existing recipient, use the `mtncloud_contact` data source and reference its numeric ID instead. Verify the recipient and endpoint before deployment.

- `mtncloud_monitoring_check` takes `check_interval` in milliseconds. Use `jsonencode` for type-specific config. The check type is immutable and config is not read back.
- Use `mtncloud_monitoring_group` to roll up multiple checks. Choose `min_happy` based on the required number of healthy checks.
- Scope `mtncloud_monitoring_alert` to the requested check IDs. Use `all_checks = true` only for an account-wide request. Verify delivery separately from Terraform success.

## Object storage

`mtncloud_storage_bucket` registers an S3-compatible store. Distinguish its MTN display name (`name`) from the S3 bucket (`bucket_name`). Set `create_bucket = false` when only registering an existing bucket. Confirm endpoint and retention settings before introducing automatic deletion.

For a private archive backed by that store, set `mtncloud_archive_bucket.storage_provider` to the store's **name**, for example `mtncloud_storage_bucket.store.name`. Changing the backing store replaces the archive resource.

Inject S3 keys via sensitive inputs. Sensitive values can persist in state. The API never returns `secret_key`, so preserve its source after import and verify rotations separately.
