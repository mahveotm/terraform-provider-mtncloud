---
page_title: "Lifecycle and verification matrix"
description: "Check what Terraform can delete, which operations ran in a test tenant and which outcomes remain unverified."
---

# Lifecycle and verification matrix

## Before you import or destroy

| Managed object | What happens on removal |
|---|---|
| [VM settings](adoption.md) | Terraform stops managing the settings and leaves the VM intact. |
| The full VM | Terraform can delete the VM, including during replacement. Back up its data first. |
| A [catalog order](#catalog-orders) | Forgetting a receipt leaves the service billable. Only certain orders allow separate, explicit VM deletion. |

Import is supported except for [load balancer IP allocations](../resources/load_balancer_floating_ip.md)
and [backend member groups](../resources/load_balancer_member_group.md). Check the
[resource lifecycle table](#resource-lifecycle-and-limits) and the resource
schema for replacement rules.

## How to read the results

**Live** means someone ran the operation in an MTN Cloud test tenant.
**Simulated** means a local test supplied the API response or input records.
**Unverified** means the outcome still needs confirmation. Results can vary
with permissions, quotas and network access. Some checks used a development
build. See the [upgrade guide](upgrading.md) for changes across v0.6 releases and later builds.

## Support levels

Choose a level for the **operation** you intend to use. A successful
inventory read does not qualify a related write. These levels describe
evidence from the test environment. They carry no uptime or response-time
commitment. Treat operations without a matching result as unverified.

| Level | Evidence | Scope and limits |
|---|---|---|
| Live verified | The named outcome was observed against MTN. | Private VM and network import with matching configuration, router updates, automatic VM power transitions, archive registration checks, credential rotation and invoice reads. Confirm your tenant supports the same operations. |
| Preview | A live test covered part of the workflow. | HTTP requests timed out during failover before the surviving backend served all probes. Recovery protection used signed synthetic evidence. Security group policy changes need separate packet tests. |
| Experimental | Evidence covers plans, workflow receipts or simulations. | Managed database, messaging and cache delivery, peering traffic and storage registration key rotation need independent verification before deployment. |
| Environment blocked | A required permission, capability or quota was unavailable. | Certificate upload, independent disk attachment, native snapshot restore and the latest isolated rule lifecycle need another live run. Check the current tenant before retrying. |

For an operational decision, check the detailed results below and the
[dated records](https://github.com/mahveotm/terraform-provider-mtncloud/blob/main/contributing/verification-records.md).
Older evidence may come from a different build. Repeat the relevant checks
against the exact release, permissions and network you intend to use.

## Recovery checks

| Question | What the test showed | Limits |
|---|---|---|
| Can Terraform assess recovery records? | **Live VM, simulated records.** Terraform accepted matching signed test records and rejected a disk mismatch and a recovery time over the limit. | The [readiness check](snapshot-recovery.md) did not run a backup or restore. |
| Can Terraform block deletion? | **Live VM, simulated records.** [Recovery protection](../resources/instance.md) blocked saved plans for deletion, replacement and policy removal when records expired or changed. Fresh records allowed replacement. | Only the protected Terraform resource enforces the policy. It relies on a trusted external verifier. |
| Was application data restored? | **Live PostgreSQL restore.** The verifier restored a test ledger from one private VM onto another. An application read confirmed the balances and data digest. | The drill covered one application. Native MTN backup results, whole-VM recovery and site failover remain unverified. |
| Did Terraform accept the drill output? | **Simulated API for the successful review.** In the live test Terraform rejected the records because the source VM had already been deleted. | A successful end-to-end review with the source VM still present remains unverified. |

See the [PostgreSQL walkthrough](https://github.com/mahveotm/terraform-provider-mtncloud/blob/main/examples/disaster-recovery-drill/postgresql.md)
and the [dated test results](https://github.com/mahveotm/terraform-provider-mtncloud/blob/main/contributing/verification-records.md#2026-12-19--postgresql-application-recovery)
for setup, timings and cleanup.

## Automated live checks

The [acceptance guide](https://github.com/mahveotm/terraform-provider-mtncloud/blob/main/contributing/acceptance-testing.md)
explains how to run `make catalog-check` for HTTPS GET requests only.
`make acceptance` also creates and removes a monitoring group.
`make acceptance-full` runs all five suites in sequence. Each write
requires a successful check that the resource ID is absent after cleanup.

| Area | Verified live | Outside this check |
|---|---|---|
| Catalog forms | Enabled appliance workflows and selected placement and product field names on ten products | Dynamic values, order submission, delivery, connectivity and pricing |
| Monitoring groups | Create one empty group, update its threshold, rename in place, import, destroy and check both names are absent | Monitoring a workload or delivering an alert |
| Compute | Checked inventory and verified a specific VM's network membership using an existing fixture | VM creation, modification and deletion |
| Security | Created a disabled credential, updated its description, imported it and verified deletion | Application authentication |
| Automation | Changed the cron expression and name of an unattached execute schedule, imported it and verified deletion | Job execution |
| Networking | Created an active, unattached security group, imported it and verified deletion | Rule enforcement and traffic delivery |

## Separate live exercises

The [dated verification records](https://github.com/mahveotm/terraform-provider-mtncloud/blob/main/contributing/verification-records.md)
describe the test conditions and cleanup for these checks.

| Area | Verified live | Limits |
|---|---|---|
| Onboarding | Terraform 1.14 returned the same group inventory with signed v0.6.5 and the local build. A mismatched tenant was rejected. | The local build was tested before publication. |
| Upgrade from v0.6.5 | A private network upgraded and imported with clean plans. Two imported VMs planned cleanly after omitting an unrecorded `create_backup` argument. | Before the fix, explicit `false` proposed replacement on both versions. A v0.6.5 import against a simulated API verified the new guard for missing backup, shutdown and expiry settings. The fix has no live VM retest yet. |
| Monitoring group recovery | A proxy dropped real create and update responses. Import recovered the verified ID, refresh recovered the update and a read confirmed deletion. | A lost create response requires manual reconciliation. The drill used an empty group. |
| Network replacement | A matching import produced a clean plan. An unknown project name blocked planning. The optional saved-plan checker rejected destroy-first replacement and allowed create-first replacement. | Direct apply bypasses the checker. The replacement plans were never applied. |
| Deletion safeguards | A manual backup job, private network and router returned 404 after teardown. Inventories matched their baselines. A mismatched archive registration ID blocked deletion. | Assignment changes during rate limiting and MOS object deletion errors were simulated. No backup ran. |
| Monitoring and automation | An HTTP timeout opened an incident. Changing the URL restored group health and MTN closed the incident. A local no-op task and workflow completed through the API. | This exercise excluded notifications, guest execution and scheduled workloads. |
| Rule synchronization | An imported legacy rule returned null for `cloud_synced`. Refreshes with synthetic catalog identities in local state returned true and false against live group data. | Quotas blocked fresh group creation in all ten visible projects. Synchronization of a newly ordered rule remains unverified. |
| [Billing and spending controls](billing.md) | Both `running_price` and `total_price` matched live API reads. A limit between them blocked creation based on the account total. A zero limit and a currency mismatch blocked provisioning. An allowed security group was deleted under a zero limit. | Observed resource invoices lacked project IDs. Estimated charges can lag usage. Wallet credit and effective MTN allowances remain unknown. |
| [Upgrade from v0.6.4](upgrading.md) | Empty plans for a VM, imported settings, schedules, assignment, credential, security group and rule, private load balancer, pool and listener. Credential migration preserved the ID. | Pending rule synchronization limited drift checks. Storage key migration used a simulated API. |
| Production readiness | Exposure and combined checks blocked promotion on unexpected permits and unresolved references even when recovery evidence passed. | A clean promotion used simulated data. |
| Tenant and placement controls | Invalid tenant, principal, approval or CIDR blocked plans. Withdrawing network approval blocked VM refresh and preserved state. | Identity renewal under cross-tenant throttling was simulated. |
| Instance exposure | Matched 12 rule IDs on a private VM and checked policy violations against an allowlist. | Two peer references remained unresolved. Reviewing rules cannot establish packet delivery. |
| Access review | Detected conflicting grants and a missing roster entry. Rejected a wrong tenant. | Covers visible permissions only. No assignments changed. |
| Privileged activity | Reconciled 19 events across four API pages for a fixed window. A separate check matched IDs, actors and outcomes for 24 events. | Missing object evidence leaves the review incomplete. Historical privileges and audit retention remain unverified. |
| Cypher and credentials | Rotated four credential types in place. Checked plans, state, backups, logs and diagnostics for synthetic values. | A loopback application used a test helper. Native application integration remains unverified. |

## Catalog orders

Catalog order resources support inventory receipt import. Applying a new order can incur charges. Check
[catalog spending controls](https://registry.terraform.io/providers/mahveotm/mtncloud/latest/docs#catalog-spending-controls) before
placing an order. A successful workflow
does not prove service readiness. A failed receipt can still appear as
`ORDERED`. Check `provisioning_status` and inspect any partial resources.

| Product | What Terraform can verify | Live evidence beyond the form check |
|---|---|---|
| Boost Cache | Linked VM | Failed receipt after price policy rejection |
| MySQL | Linked VM | Live plan and failed receipt |
| PostgreSQL | Linked VM | Live plan and workflow rejection detected |
| MariaDB | Linked VM | Live plan and workflow rejection detected |
| MongoDB | Linked VM | Live plan. Authenticated access unverified |
| Managed MySQL or PostgreSQL | Linked application and member drift | Single-node plans for both engines. Delivery simulated |
| RabbitMQ | Receipt and workflow | Live plan. Broker access unverified |
| Kafka | Receipt and workflow | Live plan. Broker access unverified |
| Self-managed Kubernetes | Linked cluster ID, UUID, placement and initial node roles | Live plan and failed receipt import. Price policy blocked delivery |
| MTN Container Engine | Receipt and workflow | Live plan and failed receipt import. Price policy blocked delivery |

For the first five products, permanent VM deletion requires a separate
`delete_instance_id` opt-in and original creation evidence. Import cannot
grant this authority. Verified removal has been simulated. No row establishes
authenticated service access. For all ten, `allow_forget` releases tracking
and leaves any infrastructure billable. Cluster access and maintenance
are separate operations and were tested with simulated responses.

[File storage discovery](file-storage.md) covers NFS and SMB form metadata
only. Neither product has a managed share resource.

## Resource lifecycle and limits

The [lifecycle audit](https://github.com/mahveotm/terraform-provider-mtncloud/blob/main/contributing/lifecycle-audit.md)
covers all managed resources in this checkout. The tables above
identify which operations were exercised live.

| Resource family | Terraform ownership | Evidence and limits |
|---|---|---|
| MTN Object Storage | Direct buckets and dedicated object keys | Public lifecycle and import verified. Private endpoint requires internal DNS and routing. Reserve each managed key for a single writer. |
| Database service | Read-only private member and snapshot inventory | Failed delivery checked live. Successful discovery simulated. Requires matching server and network details on single-interface VMs. Verify login and backup consistency separately. |
| Backup jobs | Schedule and retention | Live create, update, empty scheduled job warning, import and delete verified. Assign sources separately. |
| VM snapshots | Recovery point and explicit restore action | Inventory and unsupported OpenStack snapshot refusal checked live. Successful creation and rollback submission simulated. |
| Block storage | Independent disk and HVM attachment | Live discovery found no eligible storage servers. Creation, resize and attachment tested with a simulated API. |
| Instance | VM and attached infrastructure | Created and removed a disposable VM. Back up data before replacement. |
| Instance settings | Selected settings only | Adoption, description, restart, clean plan and release checked live. Review disk growth, plan, group and IP operations before using them. |
| Network | Private network | Disposable network created and removed. Remove dependants first. |
| Power schedules | Schedule and instance assignment | Automatic stop and start verified live on a disposable VM. |
| Security group rules | Managed firewall entries | Live TCP and ICMP probes confirmed blocking, allowance and revocation. IPv4 and IPv6 UDP rule lifecycle verified. UDP delivery and IPv6 packet enforcement remain unverified. |
| Load balancer | Separate parent and component resources | Live provisioning, clean plan and deletion verified. TCP health checks tracked firewall changes. A temporary public listener distributed 12 successful HTTP 200 responses evenly across two backends. Continuous probes recorded timeouts during failover. These samples cannot establish an availability guarantee. |
| Public load balancing | Allocated IP, listener and policies | Live public IP, HTTPS passthrough configuration and HTTP redirect checked. Certificate upload blocked by the gateway. TLS termination tested locally. |
| Backend groups | Instance or cluster role in one pool | Instance membership verified live. Cluster membership tested with a simulated API. |
| Environment, task, workflow and security group | Managed object | Representative imports verified against live IDs. |
| Credentials, key pairs and Cypher | Managed secret or key | Live credential rotation and encrypted SSH key replacement verified. Review replacement plans and protect historical state. |
| User and task passwords | Versioned write-only inputs | Saved plans, state and imports checked live. New user password accepted and old password rejected. Guest logins and remote task execution remain unverified. |
| Archive buckets | Archive and its backing registration ID | A live private archive rejected saved update and destroy plans with a stale registration ID. Rechecking after rate limiting was tested with a simulated API. |
| S3 storage registrations | Registration credentials | Live import and plan omitted both keys. Rotation and migration tested against a simulated API. |

For changes between releases, see the
[release history](https://github.com/mahveotm/terraform-provider-mtncloud/releases).
