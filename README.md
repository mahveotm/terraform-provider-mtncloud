# Terraform Provider for MTN Cloud

Use `mahveotm/mtncloud` to inspect and manage [MTN Cloud](https://console.cloud.mtn.ng)
infrastructure with Terraform. This community project is independent of MTN Nigeria.

For application integration, scripting, and operational automation,
see the [MTN Cloud Python SDK](https://github.com/mahveotm/mtn-cloud-python).

[Provider reference](docs/index.md) · [Examples by task](examples/README.md) ·
[What has been tested](docs/guides/support.md) · [Release notes](CHANGELOG.md)

See [billing and spending controls](docs/guides/billing.md) for invoice
reviews and optional monthly limits in v0.7.0.

## Quick start

List the groups available to your account without creating infrastructure.
You need Terraform CLI and an MTN Cloud token with permission to list groups.
Save this configuration as `main.tf` in an empty directory.

```hcl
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

Save one bearer token in a file readable only by your account. Replace the
path below and run these commands in the same directory.

```sh
unset MTN_CLOUD_TOKEN MTN_CLOUD_USERNAME MTN_CLOUD_PASSWORD
export MTN_CLOUD_TOKEN_FILE=/absolute/path/to/mtn-token
terraform init
terraform validate
terraform plan
```

Look for `groups_by_id` under **Changes to Outputs**. Each key is a group ID
and each value is its name. Expect no managed resource changes. You can
stop here without applying. If the list is empty, check your tenant and
permissions in the [authentication guide](docs/guides/getting-started.md).

This example selects v0.6.4 or a later v0.6 patch. The checkout also
documents changes planned for v0.7.0. See the [upgrade guide](docs/guides/upgrading.md)
before changing an existing workspace.

## Planning a production rollout

Start with the [deployment checklist and private web reference architecture](docs/guides/getting-started.md#production-checklist).
Review [support levels](docs/guides/support.md#support-levels) for each
operation before adopting existing infrastructure. For failures, see
[troubleshooting and support](SUPPORT.md). Follow [security reporting](SECURITY.md)
for suspected vulnerabilities.

## Deployment tutorials

Choose one exercise. Each uses its own Terraform state. Start from a
[repository checkout](https://github.com/mahveotm/terraform-provider-mtncloud)
and use a test project for billable resources. The first four tutorials
work with v0.6.4. Production readiness requires the development build.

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

These examples include features planned for v0.7.0. For a local build,
follow the [validation instructions](contributing/development.md#validate-review-examples-before-release).

- [Pin tenant and project approvals](examples/secure-tenant-baseline) and
  [rotate a credential](examples/credential-rotation).
- [Review access and reconcile activity](examples/privileged-access-review).
- Check [private VM exposure](examples/vm-exposure-review) and
  [recovery objectives](examples/recovery-readiness) separately or
  [require both before promotion](examples/production-readiness).
- [Protect a VM against deletion or replacement](docs/resources/instance.md#recovery-protection)
  by requiring current, signed recovery records.

## Local development

See the [contributor guide](CONTRIBUTING.md) for setup and tests.
Use `make examples` to validate standalone examples without credentials.
`make install-local` installs the local provider as version `0.1.0`. Use
`version = "0.1.0"` only in a separate local test configuration.

## License

Licensed under the [Mozilla Public License 2.0](LICENSE).
