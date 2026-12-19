---
page_title: "Lifecycle and verification matrix"
description: "Understand deletion authority and verification limits."
---

# Lifecycle and verification matrix

54 of 56 resources document import. Load balancer floating IP allocations
and backend member groups require creation through this provider. Check each
resource schema for replacement rules.

**Live** means the operation was observed in a test tenant. **Simulated**
means the provider was exercised against a local fixture. **Unverified**
identifies an outcome that still needs confirmation. Permissions, quotas
and network access can change the results in another tenant.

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
| [Upgrade from v0.6.4](upgrading.md) | Empty plans for a VM, imported settings, schedules, assignment, credential, security group and rule, private load balancer, pool and listener. Credential migration preserved the ID. | Pending rule synchronization limited drift checks. Storage key migration used a simulated API. |
| Recovery readiness | Verified signed synthetic records against a live VM and its disk. Rejected mismatched disks and a missed recovery time objective. | This review used synthetic evidence. The separate restore drill is described below. |
| [VM recovery protection](https://github.com/mahveotm/terraform-provider-mtncloud/blob/main/docs/resources/instance.md#recovery-protection) | Enabled in place. Blocked saved plans after evidence changed. Replaced and deleted a protected VM with fresh records. The replacement rejected the original VM's records. | Signed synthetic evidence. Covers deletion by the protected Terraform resource only. |
| Production readiness | Exposure and combined checks blocked promotion on unexpected permits and unresolved references even when recovery evidence passed. | A clean promotion used simulated data. |
| PostgreSQL restore drill | The verifier restored a synthetic PostgreSQL ledger between two private MTN VMs and signed matching records. Terraform rejected a missing source. | Positive review of verifier output used a simulated MTN API. Native backup results, whole-VM recovery and site failover remain unverified. |
| Tenant and placement controls | Invalid tenant, principal, approval or CIDR blocked plans. Withdrawing network approval blocked VM refresh and preserved state. | Identity renewal under cross-tenant throttling was simulated. |
| Instance exposure | Matched 12 rule IDs on a private VM and checked policy violations against an allowlist. | Two peer references remained unresolved. Reviewing rules cannot establish packet delivery. |
| Access review | Detected conflicting grants and a missing roster entry. Rejected a wrong tenant. | Covers visible permissions only. No assignments changed. |
| Privileged activity | Reconciled 19 events across four API pages for a fixed window. | Missing object evidence leaves the review incomplete. Historical privileges and audit retention remain unverified. |
| Cypher and credentials | Rotated four credential types in place. Checked plans, state, backups, logs and diagnostics for synthetic values. | A loopback application used a test helper. Native application integration remains unverified. |

## Catalog orders

All ten previews support inventory receipt import. A successful workflow
does not prove service readiness. A failed receipt can still appear as
`ORDERED`. Check `provisioning_status` and inspect any partial resources.
See [catalog spending controls](../index.md#catalog-spending-controls).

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
| Private load balancer | Separate parent and component resources | Live provisioning, clean plan and deletion verified. TCP health checks tracked firewall changes on one backend. Price policy prevented a second backend for failover. |
| Public load balancing | Allocated IP, listener and policies | Live public IP, HTTPS passthrough configuration and HTTP redirect checked. Certificate upload blocked by the gateway. TLS termination tested locally. |
| Backend groups | Instance or cluster role in one pool | Instance membership verified live. Cluster membership tested with a simulated API. |
| Environment, task, workflow and security group | Managed object | Representative imports verified against live IDs. |
| Credentials, key pairs and Cypher | Managed secret or key | Live credential rotation and encrypted SSH key replacement verified. Review replacement plans and protect historical state. |
| User and task passwords | Versioned write-only inputs | Saved plans, state and imports checked live. New user password accepted and old password rejected. Guest logins and remote task execution remain unverified. |
| S3 storage registrations | Registration credentials | Live import and plan omitted both keys. Rotation and migration tested against a simulated API. |

For changes between releases, see the
[release history](https://github.com/mahveotm/terraform-provider-mtncloud/releases).
