---
page_title: "mtncloud_instance Resource - mtncloud"
subcategory: "Compute"
description: |-
  Manages the lifecycle of an MTN Cloud virtual machine (VM), including deletion.
---

# mtncloud_instance (Resource)

Manages the lifecycle of an MTN Cloud virtual machine (VM), including deletion.

## Example Usage

```terraform
# Configure group and project on the provider and choose a matching VM type,
# service plan and network. This VM uses the project's default security group.
resource "mtncloud_instance" "web" {
  name       = "web-01"
  type       = "MTN-CS10"
  plan       = "G2S4"
  network_id = 123 # Replace with an active network ID in this project.

  # Optional settings for a second network, a data disk and a public IP.
  # additional_network_ids = [124]
  # data_volumes          = [{ name = "logs", size_gb = 25 }]
  # floating_ip_pool      = "public"
  # power_state           = "running"

  # labels_all and tags_all include any provider defaults.
  labels = ["web"]
  tags   = { role = "web" }
}
```

## Lifecycle

Changing the primary network or provisioning workflow replaces the VM. Back up its
disks before replacement. To manage settings without owning VM deletion, use
[instance settings](instance_settings.md).

## Placement

VM creation uses the first cloud reported for the group. The provider's
`cloud_id` filter affects discovery only. Select a group with a single
cloud for unambiguous placement.

The service plan is resolved in the instance's project. Two projects can have
different IDs for the same plan name. The initial root disk uses the plan's
storage size, which must be a positive whole number of GiB.

New instances require a primary network. For a managed network, set `network_id = tonumber(mtncloud_network.app.id)`.
The network must be active and belong to the selected project, group and cloud.
The provider leaves address assignment to that network. Changing the primary
network replaces the instance. The project default security group stays
attached alongside any custom groups. Review its rules before relying on
a [gateway-specific ingress rule](https://github.com/mahveotm/terraform-provider-mtncloud/tree/main/examples/private-api).

## Provisioning workflows

Set `workflow_id` to a provisioning workflow ID to configure a VM during
creation. The [Linux worker example](https://github.com/mahveotm/terraform-provider-mtncloud/tree/main/examples/automated-provisioning) runs a
`postProvision` task and exports the instance ID for a separate job.
Editing the task does not rerun provisioning on an existing VM. Changing
`workflow_id` replaces the VM.

## Temporary instances

For a [short-lived test VM](https://github.com/mahveotm/terraform-provider-mtncloud/tree/main/examples/temporary-vm), set `shutdown_days = 1` and
`expire_days = 2` at creation. Shutdown stops the VM and retains its disks.
Changing either setting replaces the VM. Run `terraform destroy` in the
test's dedicated state when the job finishes. If MTN removes an expired VM,
a subsequent apply can recreate it while it remains in configuration.

## Management agent

Omit `install_agent` to detect connectivity when creating the instance. The
provider enables the agent if the primary network is attached to a router with
an external network. Secondary networks do not affect this choice. If the router
lookup fails, the provider warns and keeps the previous default of enabling
the agent.

Set `install_agent = true` or `install_agent = false` to skip the lookup.
For example, disable the agent when firewall rules block access to MTN Cloud.
Terraform retains the chosen value across network topology changes. Changing
the value explicitly replaces the instance.

### Verifying installation

`install_agent` controls what Terraform requests. Read `agent_status` to see
what MTN reports after provisioning or refresh.

| Status | Meaning |
| --- | --- |
| `installed` | MTN explicitly reports the agent installed. |
| `not_installed` | MTN explicitly reports the agent absent. |
| `not_requested` | Installation was disabled and no agent evidence was returned. |
| `restricted` | The account cannot read the optional agent details. |
| `unverified` | The available evidence is insufficient, including while provisioning. |

The provider checks embedded server data first. For a single server, it can
also read the container and server records. Terraform records `agent_source`
and `agent_version` when available. To inspect the latest heartbeat, run
`TF_LOG_PROVIDER=DEBUG terraform plan -refresh-only` and look for
`agent_last_update` in the provider logs. Heartbeats stay out of state so
routine check-ins do not cause refresh differences. A running VM, a version
string or a past update alone cannot confirm installation or current health.
No guest login, workflow or network change is required. With
`wait_for_ready = false`, refresh after provisioning to check the result.

## Troubleshooting provisioning

For failed VMs the provider looks up the latest process for the instance,
including the failed step when available. If the process list is restricted
or unavailable, the provider can use instance history. Optional lookups
have a short timeout. Failure to read them does not remove a VM from state.
Reading the instance and its managed security group membership still requires
permission. A timeout includes the last observed status. Near the deadline,
the provider checks the VM history for a process waiting for agent connectivity.
Use the process ID to review activity in MTN Cloud. Confirm the primary route
and firewall access, then check the next Terraform plan before retrying.

## Recovery protection

Add this optional block inside `mtncloud_instance` to require a verified
recovery point and restore drill before Terraform can delete the VM,
including the old VM during replacement. Existing VMs and imports have no
protection until the block has been applied. Apply it separately before
planning a replacement.

```hcl
recovery_protection {
  backup_id           = 42
  max_rpo_minutes     = 15
  max_rto_minutes     = 60
  max_drill_age_days  = 90
  evidence_public_key = var.verifier_public_key
  backup_record_file  = "/run/evidence/backup.jws"
  drill_record_file   = "/run/evidence/drill.jws"
}
```

1. Pin a trusted Ed25519 public key and an external backup series.
   Keep the signing key outside Terraform. Use a verifier that tests the
   workload and covers the VM's actual disks. A synthetic test ledger
   cannot establish recovery of a production database.
2. For each destructive run, generate a fresh unpredictable challenge
   in trusted CI, for example with `openssl rand -hex 16`. Give it to
   the verifier as `review_id`. Set `MTN_CLOUD_RECOVERY_REVIEW_ID` to
   that same value for plan and apply. Never derive it from the receipts.
   Use 16 to 128 ASCII letters, digits, underscores or hyphens.
3. Provide the [signed records](https://github.com/mahveotm/terraform-provider-mtncloud/blob/main/docs/guides/snapshot-recovery.md#record-format)
   at the saved paths on both runners. Use verified HTTPS and a role that
   can read the VM, its disk inventory and outstanding restores. An unknown
   restore status, invalid evidence or missed objective blocks deletion.

Terraform saves the policy, public key and paths in VM state. Removing
the whole resource from configuration still invokes the saved policy.
Editing or removing just the block requires successful verification under
the **previous** policy. Keep the old key and evidence source available
through that change. Protect state, CI configuration and verifier access.

The provider checks destroy plans and replacements it can identify, then
checks again immediately before each DELETE attempt, including saved plans
and retries. Terraform can initiate a replacement itself, for example
with `-replace` or taint. The provider may first see that deletion during
apply. With `create_before_destroy`, the new VM may already exist when
the old VM's deletion is blocked. A missing VM or removal already underway
requires no new delete request.

This guard covers Terraform deletion of this resource only. It cannot stop
console operations, automatic expiry, state removal or another resource
that owns the same VM. A failed or incomplete VM can also fail the review.
Investigate it in MTN Cloud. There is no force override in this block.

## Confirming deletion

Terraform waits for MTN to return HTTP 404 for the instance before releasing
its dependencies. A VM in `pendingRemoval` still exists. If deletion times
out or MTN denies the confirmation read, Terraform keeps the instance in
state. Check its activity and permissions, then retry the destroy. If the
VM is already being removed, the provider resumes checking its status.

If MTN explicitly refuses deletion because the VM is still provisioning,
the provider polls its status and retries deletion once the VM settles.
If removal starts in the meantime, the provider only checks for completion.
The original `timeouts.delete` limit covers the entire operation, including
this wait and the single retry. The default is 20 minutes.

During status polling, transient gateway errors (502, 503, 504) retry only
the read within the operation deadline. If MTN continues to refuse deletion,
keep the state and check provisioning activity with MTN support. Verify
the VM and its disks are gone before ordering a replacement.

## Additional networks and storage

Each secondary network must be active and in the same cloud, group and project
as the primary network. Add secondary networks and data disks at creation
or append them to a running single-server VM. Keep every existing data disk
and secondary network in each set you edit. Removal, renaming and disk size
changes are blocked. MTN can interrupt service during a resize. Apply plan
changes separately. After an interruption, check the actual attachments
before retrying.
Import reads these attachments. Leaving the sets out of configuration keeps
them in place. The provider blocks plan changes and configuration changes that
require replacement when data disks are present. Explicit destruction can
still delete disks. Back up the data before destroying an instance.

## Power and public addresses

With `floating_ip_pool`, the provider resolves the pool name in the selected
project and requests the address as part of VM provisioning. Keep
`wait_for_ready = true` so Terraform can confirm the address once the VM runs.
The provider then applies the desired power state if configured.
Removing `power_state` leaves the current power state unchanged.

The [recovery drill](https://github.com/mahveotm/terraform-provider-mtncloud/tree/main/examples/disaster-recovery-drill) uses `stopped` between
exercises and `running` during a restore. A new VM still boots before the
provider stops it. Check the restored service separately because VM power
state alone does not establish readiness.

Some images acknowledge suspend requests but continue running. The provider
reports an error if MTN still reports a running VM after two minutes. While
MTN reports `suspending`, it waits up to the configured operation timeout.
If you retry while MTN still reports `suspending`, the provider resumes
checking status without sending a second suspend request.
Use `stopped` when the image does not support suspension.

A floating IP requires a single server and router connectivity to the external
network. Choose either `floating_ip_pool` or `os_external_network_id`. Prefer
the pool name because pool IDs vary by project. Adding a pool to an existing
VM uses MTN's separate attachment operation, which can time out even with a
matching router. Terraform will not replace the VM to allocate an address. To switch
pools, remove `floating_ip_pool` and apply before configuring the new name.
Detaching an address can leave it allocated to the project. Check the
project's unassigned addresses in MTN Cloud after removing the pool.
Import reports `external_ip` without taking ownership of the address.
If you create the router in the same configuration, add a dependency on
the router so the gateway is ready before the provider requests an address.
If MTN accepts a request but does not confirm the address change, check the
server in the console and refresh the instance before retrying.

<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `name` (String) Name of the instance. Changing it forces a new instance.
- `plan` (String) Service plan name, code or numeric ID in the target project, for example `G2S4`. Changing the plan can restart the VM.
- `type` (String) Instance type code (e.g. `MTN-CS10`). Changing it forces a new instance.

### Optional

- `additional_network_ids` (Set of Number) Secondary network IDs in the same project. Additions require one running server and can interrupt service. Removal and edits are blocked. Omit to preserve existing interfaces.
- `availability_zone` (String) Availability zone. Defaults to the provider's `availability_zone`. Changing it forces a new instance.
- `create_backup` (Boolean) Request backups during provisioning. Changing a recorded value replaces the VM. If absent from state for an existing VM, omit this argument even when the desired value is `false`.
- `create_user` (Boolean) Whether to create a cloud-init user on provisioning. Defaults to `true`. Changing it forces a new instance.
- `data_volumes` (Attributes Set) Data disks provisioned alongside the root disk. Additions require one running server and can interrupt service. Removal and edits are blocked. Omit to preserve existing disks. (see [below for nested schema](#nestedatt--data_volumes))
- `description` (String) Human-readable description of the instance.
- `environment` (String) Environment the instance belongs to (e.g. `production`).
- `expire_days` (Number) Positive number of days before automatic expiry. Changing a recorded value replaces the VM. Omit if the existing VM has no recorded value.
- `floating_ip_pool` (String) Project floating IP pool name. Removing this detaches the managed address from the VM. Requires wait_for_ready.
- `group` (String) Group name. Required here or on the provider at creation. The provider uses the group's first cloud. With a placement policy the group must have exactly one cloud. Changing the group replaces the VM.
- `install_agent` (Boolean) Install the management agent. When omitted, the provider checks the primary network for a router with an external network at creation. Set `true` or `false` to override detection. Changing the value replaces the instance.
- `labels` (List of String) Labels applied to the instance. Merged with the provider's default_labels into `labels_all`.
- `network_id` (Number) Primary network ID in the selected project. Required for new instances. Changing the network replaces the instance.
- `os_external_network_id` (String) ID of the external (OpenStack) network to attach. Changing it forces a new instance.
- `power_state` (String) Desired power state (running, stopped or suspended). Omit to leave power unmanaged. Requires wait_for_ready.
- `recovery_protection` (Block List) Require signed recovery evidence before Terraform deletes or replaces this VM. Set MTN_CLOUD_RECOVERY_REVIEW_ID independently for the destructive run. Changing or removing this block requires a separate apply under the saved policy. (see [below for nested schema](#nestedblock--recovery_protection))
- `resource_pool` (String) Project name or pool code. Defaults to the provider project. Without a default, the provider can select a project automatically only when exactly one is available. Changing the project replaces the VM.
- `security_group` (String) Primary security group name. Defaults to `default`.
- `security_groups` (List of String) Additional security group names to attach to the instance.
- `shutdown_days` (Number) Positive number of days before automatic shutdown. Changing a recorded value replaces the VM. Omit if the existing VM has no recorded value.
- `tags` (Map of String) Tags applied to the instance. Merged with the provider's default_tags into `tags_all`.
- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))
- `wait_for_ready` (Boolean) Wait for the new VM to reach `running` before applying any requested power state. Defaults to `true`. Required for placement policy checks, `power_state` and `floating_ip_pool`.
- `workflow_id` (Number) ID of a provisioning workflow to run at create time. Changing it forces a new instance.

### Read-Only

- `agent_source` (String) Source of the observed agent fields (`instance`, `container` or `server`), when available.
- `agent_status` (String) Agent installation evidence reported by MTN. Values are `installed`, `not_installed`, `not_requested`, `unverified` and `restricted`.
- `agent_version` (String) Management agent version reported by MTN, when available.
- `cloud_id` (Number) ID of the cloud/zone the instance was provisioned in.
- `external_ip` (String) External/public IP address of the instance, if assigned.
- `group_id` (Number) Resolved numeric ID of the group.
- `id` (String) Numeric identifier of the instance.
- `labels_all` (List of String) Effective labels: the provider's default_labels merged (union) with `labels`.
- `layout_id` (Number) Resolved instance type layout ID used to provision.
- `plan_id` (Number) Resolved numeric ID of the service plan.
- `primary_ip` (String) Primary (internal) IP address of the instance.
- `resource_pool_id` (String) Resolved resource pool ID (e.g. `pool-123`).
- `status` (String) Current status of the instance.
- `tags_all` (Map of String) Effective tags: the provider's default_tags merged with `tags` (resource values win).

<a id="nestedatt--data_volumes"></a>
### Nested Schema for `data_volumes`

Required:

- `name` (String) Unique data disk name other than root.
- `size_gb` (Number) Disk size in GiB.


<a id="nestedblock--recovery_protection"></a>
### Nested Schema for `recovery_protection`

Required:

- `backup_id` (Number) Stable ID of the external backup series for this VM.
- `backup_record_file` (String) Path to the signed backup record on the Terraform runner.
- `drill_record_file` (String) Path to the signed drill record on the Terraform runner.
- `evidence_public_key` (String) Independently pinned Ed25519 public key, encoded as unpadded base64url.
- `max_drill_age_days` (Number) Maximum age of the successful restore drill in days.
- `max_rpo_minutes` (Number) Maximum backup age and observed data loss in minutes.
- `max_rto_minutes` (Number) Maximum observed restore time in minutes.


<a id="nestedblock--timeouts"></a>
### Nested Schema for `timeouts`

Optional:

- `create` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).
- `delete` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours). Setting a timeout for a Delete operation is only applicable if changes are saved into state before the destroy operation occurs.
- `read` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours). Read operations occur during any refresh or planning operation when refresh is enabled.
- `update` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).

## Import

Use the numeric VM ID. Import grants Terraform control over deletion.

**Upgrading from v0.6.5.** Adding a missing creation setting, even
`create_backup = false`, can replace an imported VM on v0.6.5.
Version 0.7.0 blocks the plan when that setting is absent from state.
[Check the recorded settings](../guides/upgrading.md)
and inspect the plan before applying.

```shell
# Instances are imported by their numeric ID.
terraform import mtncloud_instance.web 123
```

Use the instance type code, service plan name and group name
returned by MTN Cloud. Import stops if the instance response lacks the name,
type, plan or group. Give the provider read access to the project and the
instance's security groups.

MTN Cloud reports group membership without distinguishing the primary group.
Import puts a single custom group in `security_group`. With several custom
groups, use `security_group = "default"` and list the others in
`security_groups` in alphabetical order. Updates keep the project's default
group attached.

When the provider's `project` or `resource_pool` matches the observed project
code, import keeps that code. Otherwise it uses the project name. Use the
same spelling in the resource or omit `resource_pool` to retain placement.
A plan that switches between equivalent spellings stops before replacement.
When keeping the same group, resolve any new `resource_pool` expression
before planning so Terraform can verify the project before replacement.

Import restores positive `shutdown_days` and `expire_days` values returned by
MTN Cloud. Keep the values recorded in state. Changing or removing a
recorded value can replace the VM. If an older import or an API response
left either value unset in state, adding it now stops the plan. Omit the
unrecorded argument and verify the actual schedule in MTN Cloud.

If Terraform has no recorded `create_backup` value for an existing VM,
omit this argument. The provider stops planning if you supply it, even
as `false`, because adding a provisioning option would replace the VM.
This also applies to VMs created with the argument omitted. Keep any
recorded value unchanged and verify ongoing backup protection separately.

When the API omits `create_user`, import assumes `true`. Review the first
plan before applying, especially for provisioning options MTN Cloud does not
return. If a create fails after MTN Cloud assigns an ID, Terraform keeps that
ID in state. Check the next plan for replacement before retrying.
