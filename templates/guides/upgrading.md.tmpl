---
page_title: "Upgrading from v0.6.4"
description: "Check a provider upgrade before rotating credentials or changing existing infrastructure."
---

# Upgrading from v0.6.4

The baseline procedure also applies to v0.6.5. Its schema and upgrade
fixture were tested separately from the earlier live v0.6.4 exercises.
See the [verification matrix](support.md#separate-live-exercises).

Evaluate the changes planned for v0.7.0 in a test workspace. Select
the new version only after it appears in the Registry. Keep the provider upgrade and any secret migration
in separate plans.

## Establish a baseline

1. Choose one workspace and suspend competing applies. Confirm the backend,
   tenant and project. Record the Terraform CLI version and the installed
   `mahveotm/mtncloud` version in `.terraform.lock.hcl`.
2. Save your configuration and lock file. Take a versioned backend snapshot
   or use `terraform state pull` to a restricted, encrypted location outside
   the repository. State and saved plans can contain plaintext credentials.
3. With the existing configuration, run `terraform init -lockfile=readonly`
   and `terraform plan -detailed-exitcode`. Resolve existing drift before
   changing versions. Record IDs for any critical resources and attachments.

## Review the upgrade

Once published, set the version constraint for `mahveotm/mtncloud` to
`= 0.7.0` in the existing `required_providers` block. Preserve any provider
aliases, module mappings and placement controls. Pin unrelated dependencies
before using `-upgrade` because it may update them too.

```sh
terraform init -upgrade
git diff -- .terraform.lock.hcl
terraform validate
terraform plan -detailed-exitcode
```

Check the selected version and lock file changes. Exit code **0** means
an empty plan, **1** indicates an error and **2** means there are proposed
changes. Stop on any unexpected action. Do not apply a replacement to
resolve an import or refresh error.

| Existing state | What to verify |
|---|---|
| Network or VM project | Keep the existing project spelling. Switching between an equivalent name and code can block the plan. Resolve project expressions before replacing infrastructure. |
| Archive bucket | Refresh before saving a plan. Compare the new `storage_provider_id` with the original registration, especially if names were reused. Stop on a mismatch. |
| VM and instance settings | Keep the original VM ID, private interfaces, disks and power state. Avoid managing the same VM with both resources. |
| Power schedule | Verify the schedule ID, enabled flag, time zone and VM assignment. |
| Security group rule | Compare the rule identity, direction, protocol, ports and remote. A pending synchronization warning limits drift detection even with an empty plan. |
| Load balancer | Confirm the parent ID, listener port and target pool remain unchanged. |
| Storage registration | Review both keys after import. Keep the backing bucket separate from the registration. |

Check the VM shutdown and expiry intervals against MTN after import.
For an existing VM, compare `create_backup`, `shutdown_days` and
`expire_days` with `terraform state show`. Keep recorded values unchanged.
Omit arguments that have no value in state. The provider stops planning
if you add one, even `create_backup = false`, because this would replace
the VM. Older imports can lack both intervals even when MTN reports them.
For a [saved replacement plan](billing.md#check-replacement-order-before-applying-a-saved-plan),
review the order of deletion and creation even with spending controls enabled.

If adopting existing resources, follow the
[adoption guide](https://registry.terraform.io/providers/mahveotm/mtncloud/latest/docs/guides/adoption).
Do not reimport resources already tracked at the correct address.

## Migrate secrets separately

Legacy sensitive inputs still work. Terraform 1.11 or newer supports
write-only inputs with ephemeral variables. In an existing credential,
replace `password` with `password_wo` and a positive version. Leave the
resource address, name, type and username unchanged.

```hcl
variable "rotated_password" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "mtncloud_credential" "app" {
  name                = "app"
  type                = "username-password"
  username            = "svc"
  password_wo         = var.rotated_password
  password_wo_version = 1
}
```

Supply a fresh password at plan and apply through your secret manager.
Review the in-place change and coordinate rotation with consumers. Increase
the configured version for each subsequent update, including metadata
changes. Changing only the ephemeral value does not trigger rotation.
For storage registrations use `access_key_wo` and `secret_key_wo` with
their respective versions. Changing a key pair version replaces the key
pair. Plan that cutover separately to avoid losing access.

After applying the reviewed migration, verify the original ID, test the
new credential and check for an empty follow-up plan. Prior state versions,
backups and migration plans may still contain old values. Protect those
copies and revoke obsolete credentials after testing.

## If verification fails

Before applying, revert the version constraint and lock file together
and repeat initialization and planning. After a write, inspect MTN and
the current state first. Restoring a state snapshot cannot undo cloud
changes. An older provider may reject newer state. Stop concurrent writes,
preserve the current snapshot and reconcile any partial changes before
considering backend recovery.
