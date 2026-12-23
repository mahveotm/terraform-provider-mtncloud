# Terraform Provider for MTN Cloud

Use `mahveotm/mtncloud` to inspect and manage [MTN Cloud](https://console.cloud.mtn.ng)
infrastructure with Terraform. This community project is independent of MTN Nigeria.

[Registry documentation](https://registry.terraform.io/providers/mahveotm/mtncloud/latest/docs) ·
[Examples by task](examples/README.md) · [Verification and limits](docs/guides/support.md) ·
[Release notes](CHANGELOG.md)

## Quick start

Use Terraform CLI 1.5 or later and an MTN Cloud account with permission to
list groups. A group identifies a set of clouds available to your account.
This example reads the group IDs and names without creating infrastructure.

[Obtain an API token](docs/guides/getting-started.md#choose-one-sign-in-method)
and store the token alone in a private file outside the project.
Copy [the provider example](examples/provider/provider.tf) into `main.tf`
in an empty directory.

```hcl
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

Check that `MTN_CLOUD_URL` is unset for the default console or points to
your approved HTTPS console. Replace the token file path and run the
following commands in that directory.

```sh
unset MTN_CLOUD_TOKEN MTN_CLOUD_USERNAME MTN_CLOUD_PASSWORD MTN_CLOUD_VERIFY_SSL
export MTN_CLOUD_TOKEN_FILE=/absolute/path/to/mtn-token
terraform init
terraform validate
terraform plan
```

`terraform init` installs the provider. Check the selected version in
`.terraform.lock.hcl` and commit the lock file with your configuration.
Look for `groups_by_id` under **Changes to Outputs**. You can stop here or
[create and remove your first monitoring group](docs/guides/getting-started.md#create-your-first-resource).
For an empty result or a failed request, see [troubleshooting](docs/guides/getting-started.md#check-the-result).

## Which version to use

The example selects the v0.6 series starting at v0.6.5. That release includes
the deployment reviews, recovery protection and catalog price controls.
The [reference in this checkout](docs/index.md) also covers
[unreleased changes](CHANGELOG.md#unreleased), including
[billing and monthly spending limits](docs/guides/billing.md).
Use the Registry version selector to match an installed release. See
[Terraform requirements](docs/guides/getting-started.md#terraform-versions)
and the [upgrade guide](docs/guides/upgrading.md) before changing a workspace.

## Planning a production rollout

Start with the [deployment checklist and private web reference architecture](docs/guides/getting-started.md#production-checklist).
Review [support levels](docs/guides/support.md#support-levels) for each
operation before adopting existing infrastructure. For failures, see
[troubleshooting and support](SUPPORT.md). Follow [security reporting](SECURITY.md)
for suspected vulnerabilities.

## Deployment tutorials

Choose one exercise. Each uses its own Terraform state. Start from a
[repository checkout](https://github.com/mahveotm/terraform-provider-mtncloud)
and use a test project for billable resources. Check the Terraform CLI
requirement in each example before you start.

| Tutorial | Infrastructure | What you will verify |
|---|---|---|
| [Connect three private tiers](docs/guides/private-networking.md) | Three VMs and an internal router | Test allowed and blocked TCP paths |
| [Balance private HTTP traffic](docs/guides/private-load-balancing.md) | A load balancer and two existing backends | Check both responses and rehearse a backend outage |
| [Adopt an existing VM](docs/guides/adoption.md) | One existing VM | Import settings, change a description and release management |
| [Restore a backup](docs/guides/backup-recovery.md) | One standby VM and a private network | Verify recovered orders and measure data loss and downtime |
| [Review production readiness](docs/guides/production-readiness.md) | An existing VM and signed recovery records | Block promotion if exposure or recovery checks fail |

## Choose a task

| Goal | Start here |
|---|---|
| Inspect an existing project | [List VMs, networks and public addresses](examples/project-inventory) |
| Adopt an existing VM | [Import selected settings](docs/guides/adoption.md) to keep VM deletion outside Terraform |
| Create a VM | [Configure a VM and restrict SSH](examples/README.md#basic-vm-example) |
| Connect services | [Plan a network](docs/guides/networking.md) or [set up a private load balancer](examples/private-load-balancer) |
| Manage storage | [Object storage](docs/guides/mos.md), [block storage](docs/guides/block-storage.md) or [file share discovery](docs/guides/file-storage.md) |
| Schedule backups | [Assign sources and check recovery points](docs/guides/snapshot-recovery.md) |
| Order a service | [Check what Terraform tracks and what stays billable](docs/guides/support.md#catalog-orders) |
| Investigate an interrupted operation | [Reconcile the request before retrying](docs/guides/recovery.md) |

## Before applying changes

- Confirm the tenant, project and network. Changing a VM's primary network
  [replaces the VM](docs/resources/instance.md#placement). Back up its data first.
- Check pricing in MTN Cloud before submitting a catalog order. A successful
  plan cannot confirm the cost. Forgetting an order can leave services running.
- Restrict access to state and saved plans. They can contain credentials
  even when Terraform hides values in terminal output.

## Deployment reviews

- [Pin tenant and project approvals](examples/secure-tenant-baseline).
- [Rotate a credential](examples/credential-rotation) in a separate workspace.
  Applying this example writes to the credential store.
- [Review access and reconcile activity](examples/privileged-access-review).
- Check [private VM exposure](examples/vm-exposure-review) and
  [recovery objectives](examples/recovery-readiness) separately or
  [require both before promotion](examples/production-readiness).
- [Protect a VM against deletion or replacement](docs/resources/instance.md#recovery-protection)
  by requiring current, signed recovery records.

## Local development

See the [contributor guide](CONTRIBUTING.md) for setup and tests.
Use `make examples` to validate standalone examples without credentials.
For scripting outside Terraform, see the
[MTN Cloud Python SDK](https://github.com/mahveotm/mtn-cloud-python).

## License

Licensed under the [Mozilla Public License 2.0](LICENSE).
