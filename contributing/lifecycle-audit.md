# Managed resource lifecycle audit

The December 23, 2026 review covered 55 resources. The table also includes
the subsequent source review of the Container Engine order. Names omit
the `mtncloud_` prefix.

This is a source review of the resource handlers in `internal/provider` and
the corresponding operations in `internal/client`. It records review targets
and residual risks. Live testing covered a subset. See [verification records](verification-records.md)
for dated live evidence and [support limits](../docs/guides/support.md).

## Shared behavior

- **ID** means the provider uses the saved ID for removal. An accepted DELETE
  or a missing object can end management without a second inventory check.
  After an interruption verify the exact remote ID and compare the inventory.
  A missing create response may leave an object without Terraform state.
  Inspect the remote inventory before repeating creation.
- **Import** is available except for the two rows marked *no import*. Check
  the resource's import syntax and inspect the first plan, especially
  for credentials and settings the API cannot return. An import does not confer proof
  of ownership or approval to delete an associated workload.
- The shared HTTP client can retry throttling and renew authentication.
  Network failures and server errors do not trigger automatic write retries.
  Rechecking a binding before a write reduces the race window without
  guaranteeing atomicity. Independent services and SDKs have separate rules.
- **Receipt** means the catalog workflow can outlive Terraform state.
  Reconcile the receipt and execution before another submission. Forgetting
  a receipt cannot cancel an order. **VM receipt** requires explicit deletion
  authorization and original creation evidence for permanent VM removal.
  Never infer a target VM from its name or an imported receipt.

## Compute, networking and storage

| Resource | Identity, change and teardown | Remaining check |
|---|---|---|
| instance | Placement, VM ID, optional recovery proof and bounded deletion wait | After an agent timeout reconcile the VM and each disk before retrying |
| instance_settings | Import by VM ID, removal releases ownership | Check the VM remains intact after release |
| instance_power_schedule | VM and previous schedule identify the assignment | Check for intervening assignment changes before detach |
| power_schedule | ID retained for create verification, deletion rereads | Check assignments and actual power state after changes |
| network | ID, project alias checks, bounded delete wait | Reconcile dependent ports and routers after failure |
| network_domain | ID with optional FQDN hint | MTN can omit the name, so verify the hint independently |
| network_peering | Group name, router membership and optional hub | Verify workflow completion and bidirectional routes |
| router | ID, peering check, single-attempt deletion and bounded wait | Recheck labels if deletion was throttled |
| ipv4_ip_pool | ID | Verify allocations have been released |
| security_group | ID, explicit project requires a group | Check attachments and description clearing with available quota |
| security_group_rule | Group with numeric or catalog rule identity | Confirm synchronization and packet delivery separately |
| archive_bucket | Archive ID and pinned registration checked for every write attempt after creation | Check older state before first refresh if names were reused |
| storage_bucket | Registration ID and origin, removal does not request backing resource deletion | Verify external data and rotate keys separately |
| mos_bucket | Owner, endpoint and bucket name | Check contents and permissions before deleting |
| mos_object | Dedicated key, exclusive writer and object evidence | Verify independently after interrupted writes |
| backup_job | ID and immutable code. Every delete attempt requires known empty assignments | Confirm retained points before lowering retention |
| instance_snapshot | VM, snapshot ID, name, marker and restore inventory. Single-attempt writes | On timeout reconcile marker and VM activity before another operation |
| volume | Matching deletion opt-in and repeated attachment checks. Resize uses one attempt | Confirm backups, attachment state and actual size |
| volume_attachment | Server and volume IDs, single-attempt link changes | Check guest mount and cloud attachment before retrying |

## Load balancing

Components use the load balancer client with network and parent references.
After a workflow timeout inspect membership before resubmitting a change.

| Resource | Identity, change and teardown | Remaining check |
|---|---|---|
| load_balancer | Network and load balancer identity | Reconcile dependent objects and VIP after failure |
| load_balancer_floating_ip | Expected public address, *no import* | Confirm release independently of listener removal |
| load_balancer_health_monitor | Parent pool and monitor reference | Reconcile health after backend recovery |
| load_balancer_l7_policy | Listener and policy reference | Verify rule ordering and routes after deletion |
| load_balancer_listener | Listener under its parent | Verify port availability after replacement |
| load_balancer_member | Pool and member reference | Confirm backend removal and connection draining |
| load_balancer_member_group | Replacement-only membership, *no import* | Compare all members after partial execution |
| load_balancer_pool | Parent and pool reference | Reconcile monitor and member cleanup |
| ssl_certificate | ID and certificate reread before and after removal | Check listener dependencies and authorization |

## Catalog

| Resource | Ownership | Remaining check |
|---|---|---|
| boost_cache_order | VM receipt | Reconcile residual disks and cache data |
| mariadb_order | VM receipt | Verify backup and delivery before permanent removal |
| mongodb_order | VM receipt | Verify data ownership and authenticated access |
| mysql_order | VM receipt | Confirm backups and instance mapping |
| postgresql_order | VM receipt | Confirm backups and instance mapping |
| managed_database_order | Receipt with application evidence | Inspect all members after workflow failure |
| kafka_order | Receipt | Reconcile brokers after partial delivery |
| rabbitmq_order | Receipt | Verify broker and retained messages |
| container_engine_order | Receipt only, no cluster ownership | Verify service delivery and remove billable infrastructure separately in MTN Cloud |
| kubernetes_order | Receipt and cluster evidence | Verify initial roles and worker drift separately |

## Identity, monitoring and automation

| Resource | Identity, change and teardown | Remaining check |
|---|---|---|
| budget | ID | Verify enabled policy effects separately |
| contact | ID | Review dependent alerts before deletion |
| credential | ID, versioned write-only secrets | Verify downstream consumers after rotation |
| cypher_secret | Secret path | Check path reuse and replacement after import |
| environment | ID | Review references from existing workloads |
| execute_schedule | ID | Check dependent jobs and workflows |
| job | ID | Verify active executions separately |
| key_pair | ID | Confirm guest key removal separately |
| monitoring_alert | ID | Verify subscriptions and delivery |
| monitoring_check | ID | Review group membership and open incidents |
| monitoring_group | ID, poll until the group returns 404 | Review linked checks and alert rules. If the create response is lost, verify ownership and import the exact ID before retrying. |
| role | ID | Confirm effective access after changes |
| scale_threshold | ID | Check dependent scaling configuration |
| task | ID | Protect write-only inputs and review nested references |
| user | ID | Reconcile sessions and effective grants |
| user_group | ID | Verify inherited membership effects |
| wiki_page | ID | Preserve content before deletion |
| workflow | ID | Inspect ongoing runs and task references |
