---
page_title: "Getting started and authentication"
description: "Configure credentials, inspect group inventory and manage a disposable monitoring group."
---

# Getting started and authentication

Start in an empty directory with [Terraform CLI](https://developer.hashicorp.com/terraform/install)
and access to an MTN Cloud tenant (your organization's account). The first
plan reads inventory. The optional second exercise creates a real object.
You do not need Go, an SDK or a separate provider download.

## Terraform versions

The provider uses [plugin protocol 6](https://developer.hashicorp.com/terraform/plugin/terraform-plugin-protocol#protocol-version-6).
The protocol is compatible with Terraform 1.0 and later. Use the minimum
specified by the example and the features you select.

| Configuration | Terraform CLI |
|---|---|
| First plan and monitoring group below | 1.5 or later |
| [VM adoption with a variable import ID](adoption.md) | 1.6 or later |
| `removed` blocks to stop managing a [volume](block-storage.md) | 1.7 or later |
| [Ephemeral values](https://developer.hashicorp.com/terraform/language/manage-sensitive-data#requirements) | 1.10 or later |
| Write-only arguments such as `password_wo` | 1.11 or later |
| [Snapshot rollback](../actions/restore_snapshot.md) and [Kubernetes changes](../actions/kubernetes_change.md) | 1.14 or later |

## Choose one sign-in method

Sign in to the [MTN Cloud portal](https://cloud.mtn.ng/login).
Account administrators can check **My Profile** for API token access as
described in the [MTN Cloud onboarding guide](https://cloud.mtn.ng/documentation/guide/get-started).
If you cannot obtain a token, ask your tenant administrator for approved
API access with permission to list groups. Scope access to the task.

The provider connects to `https://console.cloud.mtn.ng` by default. If your
tenant uses another console, set `MTN_CLOUD_URL` to its final HTTPS address
without `/api`. The client adds that path and does not follow redirects.
Verify the destination before sending credentials.

| Method | Environment variables | When an inventory request returns HTTP 401 |
|---|---|---|
| Token file | `MTN_CLOUD_TOKEN_FILE` | Rereads the file and retries once if the token changed. |
| Static token | `MTN_CLOUD_TOKEN` | Replace the token and repeat the command. |
| Password | `MTN_CLOUD_USERNAME` and `MTN_CLOUD_PASSWORD` | Attempts one new sign-in. Use only if the tenant allows password authentication. |

For a token file, store just the token, without the `Bearer` prefix, quotes or JSON,
in a regular file of at most 64 KiB outside the project. Restrict read access
to the runner account. Replace the file atomically before expiry. Some
operations allow only one attempt. [Reconcile an interrupted write](recovery.md)
before retrying.

[Provider arguments](https://registry.terraform.io/providers/mahveotm/mtncloud/latest/docs#schema) can also supply credentials.
Each argument falls back to its corresponding environment variable when
omitted. Clear other methods from both locations, including when using
aliases. Never commit credentials. Keep TLS verification enabled and clear
`MTN_CLOUD_VERIFY_SSL=false`, which overrides `insecure = false`.

## List visible groups

Save this configuration as `main.tf`. A group identifies one or more clouds.
A project (also called a resource pool) scopes workloads within a cloud.
This query lists visible groups independently of provider placement defaults.

```terraform
terraform {
  required_version = ">= 1.5"

  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = ">= 0.6.5, < 0.8.0"
    }
  }
}

provider "mtncloud" {}

data "mtncloud_groups" "visible" {}

output "groups_by_id" {
  value = { for group in data.mtncloud_groups.visible.groups : group.id => group.name }
}
```

Replace the token file path and run the commands from the new directory.

```sh
unset MTN_CLOUD_TOKEN MTN_CLOUD_USERNAME MTN_CLOUD_PASSWORD MTN_CLOUD_VERIFY_SSL
export MTN_CLOUD_TOKEN_FILE=/absolute/path/to/mtn-token
terraform init
terraform validate
terraform plan
```

`init` installs a matching release of `mahveotm/mtncloud` from the Registry.
Commit `.terraform.lock.hcl` to reuse that selection. `validate` checks the
configuration locally. `plan` reads MTN Cloud inventory and compares your
configuration with state.

## Check the result

Look for `groups_by_id` under **Changes to Outputs**. Match the IDs and
names to your tenant. Expect no managed resource changes. You can stop here.

- **Provider or argument unavailable** — Check `terraform version` and the
  selected provider in `.terraform.lock.hcl` against the [upgrade guide](upgrading.md).
- **Empty result** — Confirm the tenant and permission to list groups.
- **HTTP 401** — Check the token expiry, path, file contents and permissions.
- **HTTP 403** — Review the [denied request](recovery.md).
- **Certificate or redirect error** — Check the final console URL and the
  runner's trusted certificates with your administrator.

## Create your first resource

Use a test tenant and confirm permissions to create, read and delete
monitoring groups. Check costs and quotas first. An empty monitoring group
organizes health checks. It is separate from the placement groups listed
above and does not start a VM or probe a service.

Append this block to `main.tf`. Choose a unique name and leave the group
unattached to checks or alerts for this exercise.

```terraform
resource "mtncloud_monitoring_group" "first" {
  name      = "terraform-first-group"
  min_happy = 1
  severity  = "warning"
}
```

Run `terraform validate` and `terraform plan`. Expect one addition,
`mtncloud_monitoring_group.first`, with no changes or deletions. Run
`terraform apply` and approve only if its plan still matches. Terraform
records the group's ID in state.

```sh
terraform state show mtncloud_monitoring_group.first
terraform plan
```

Match the ID and name in the console. Expect no changes on the second plan.
If creation times out, [check inventory before retrying](recovery.md).
To clean up, remove only the monitoring group block and run `terraform plan`.
Expect one deletion for that ID. Run `terraform apply`, review the deletion
again and verify that the group is gone in MTN Cloud.

For a group with member checks, see [monitoring groups](../resources/monitoring_group.md).
For a VM, [choose a project and network](networking.md) first. Use the network
ID for the VM interface and review the security groups that control access.

## Production checklist

Use the inventory plan to establish visibility before giving a deployment
runner permission to write. Version 0.6.5 supports identity and recovery controls.
Invoice lookups and monthly spending limits require v0.7.0 or later.
See the [upgrade guide](upgrading.md) before relying on these controls.

1. **Identify the target.** Confirm the tenant ID independently and set
   `expected_tenant_id` on each provider configuration used by the deployment.
   Match the project, network and group IDs to the approved environment.
2. **Protect state.** Use a backend with access controls, encryption,
   locking and recoverable versions. Assign one owner per resource. Keep
   the dependency lock file under version control.
3. **Check capacity and cost.** Confirm quota, approved cost and an operator
   who can remove each billable object. Review [invoice limits](billing.md)
   and [support levels](support.md). Reject a rollout that
   depends on unverified behavior until you test it in your environment.
4. **Review the plan.** Start with one disposable deployment. Inspect each
   delete or replacement and the impact on dependants. Keep the approved
   plan private. Replan after changing credentials, scope or configuration.
5. **Validate service and cleanup.** Test the application from allowed and
   denied sources. Run `terraform plan -detailed-exitcode` after convergence.
   Expect exit 0. Investigate exit 2 (changes) or 1 (error). Rehearse
   cleanup and verify that MTN removed each temporary object by ID.

## Reference architecture for private HTTP

A private client reaches a load balancer on TCP 80. The listener sends
connections to a round-robin pool with two web servers on port 8080.
A monitor checks backend availability. No public address is required.

```text
Private client ──► Private VIP :80 ──► Pool ──┬──► web-a :8080
                                              └──► web-b :8080
```

Use the [private load balancer tutorial](private-load-balancing.md) with
disposable backends. Review default group rules and restrict backend
access to the intended clients and probes. This exercise uses plaintext
HTTP and synthetic content. Plan transport protection before carrying
sensitive traffic.

Verify both backend labels, stop one server, check that the other serves
requests after health checks converge, then restore it and repeat in the
other direction. Measure failed requests during each transition. An
online monitor alone cannot establish application availability. Remove
the load balancer components and independently clean up any servers and
networking created outside the tutorial.
