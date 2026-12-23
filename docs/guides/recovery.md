---
page_title: "Recovery and troubleshooting"
description: "Resolve interrupted operations, drift and service delivery failures."
---

# Recovery and troubleshooting

If a command times out after MTN accepts a request, check the console
before running it again. A second request can create a duplicate service
or repeat a restart.

1. Record the request ID, resource ID, tenant and project from the diagnostic
   or console. Check the latest activity for that resource.
2. Compare the remote object with `terraform state list` and, for tracked
   objects, `terraform state show ADDRESS`. Keep the output private.
3. If the object exists but is missing from state, confirm its identity
   and [import it](adoption.md) where supported. If the request is still
   pending, wait for a final result.
4. Run a fresh `terraform plan`. Investigate unexpected creation, replacement
   or deletion before applying.

## Find the next step

| Symptom | Check | Safe next step |
|---|---|---|
| Authentication rejected | Token expiry, final console URL and file permissions | Check the [sign-in method](getting-started.md), clear conflicting credentials and repeat the inventory plan. |
| Ambiguous inventory | Duplicate names, cloud, group and project | Select an exact ID or narrow the scope. |
| Order submitted without an ID | Catalog inventory and workflow events | Pause retries. Reconcile the receipt and import the verified item. |
| Workflow successful but provisioning failed | Event failures, spending limits and VM status | Check for partial services before ordering again. |
| Disk resize unconfirmed | Attached disk IDs, sizes and primary NIC | Refresh and inspect the guest filesystem before another write. |
| Missing state after load balancer timeout | Request ID, network and pool identity | Check [import support](support.md) for the component. Reconcile any existing allocation or member group with MTN Cloud before retrying. |
| VM waiting for an agent | Retained VM and disk IDs, process status and the last event | Wait for provisioning to settle. If MTN refuses deletion, escalate privately with the IDs. Verify both resources disappear before replacing them. |
| Floating IP changed during a retry | Current VM, server ID and address | Stop and establish who owns the new binding before planning another detach. |
| Archive registration mismatch | Backing registration ID in state and MTN | Pause writes. Confirm any reassignment independently before considering a new import. |
| Group quota exceeded | Project capacity and any group created by the previous request | Reconcile IDs before retrying. Keep existing groups intact and request capacity. |
| Rule synchronization pending | Cloud rule ID and current group inventory | Refresh after synchronization and test both allowed and denied traffic. A clean plan cannot confirm delivery. |
| Accepted restart timed out | VM status history and guest uptime | Check completion before changing the trigger again. |

## Troubleshooting HTTP 403

Use the method and endpoint in the diagnostic to identify the denied operation.
An API denial suggests checking the token scope, account role and project access.
A firewall block may include a support reference to share with MTN Cloud.
If the response is inconclusive, check proxy and IP access policies. A 403 alone
does not establish a geographic restriction. The provider omits query strings
and raw denial bodies from these diagnostics.

## Interpreting API errors

An HTTP 200 response can contain an explicit API refusal. Treat it as a
failed request and check for partial changes. An `invalid MTN flag` error
means the provider could not interpret a response field. Check the object's
current status and report the operation, provider version and redacted
diagnostic. Repeating a write can duplicate a request that already succeeded.

## Restore drill

Terraform state records resource identities and settings. You need a
separate backup to recover application data.

1. Back up state securely. Identify a recovery point and record the latest
   application transaction it contains.
2. Restore to a separate target on an isolated network. Keep the original
   service available for rollback.
3. Compare the restored data with the expected data and run an application
   read. Record how much data was lost and how long recovery took.
4. Compare both measurements with your recovery targets. Test rollback
   before scheduling cutover. Review retained volumes, IPs and orders
   for ongoing charges.

For a worked example, [restore a PostgreSQL test ledger](https://github.com/mahveotm/terraform-provider-mtncloud/blob/main/examples/disaster-recovery-drill/postgresql.md).
To check signed results or perform an in-place snapshot rollback, use the
[backup and recovery guide](snapshot-recovery.md).
