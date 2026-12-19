# Live acceptance

Run `make acceptance` with Python 3, Terraform, Go and a dedicated test tenant.
Set either `MTN_CLOUD_TOKEN_FILE` or `MTN_CLOUD_TOKEN`. Use a short-lived
credential with catalog read and monitoring group permissions. The command
checks required field names for eight products without submitting orders.
It then runs one existing Terraform acceptance test. This creates one
empty monitoring group, changes its threshold, renames it, checks import,
destroys it and checks the inventory for both names. It creates no VMs,
disks or addresses. This bounds resource use but cannot establish pricing.

The GitHub workflow runs only on main. Configure the `mtn-acceptance`
environment with main-only deployment protection and its own
`MTN_CLOUD_TOKEN` secret. Do not reuse production credentials. Restrict
manual deployments with required reviewers as appropriate. Run Live
acceptance manually first. Set repository variable `MTN_LIVE_ENABLED` to
`true` to opt into Tuesday runs at 04:17 UTC. Runs are serialized. The Go
test has a twelve-minute deadline and the workflow has twenty minutes.

## Recovery readiness acceptance

On 2026-12-19 the test role could read the MTN backup, job, result and
restore lists. All returned HTTP 200 with empty lists and zero totals.
The catalogue returned 42 backup types including active OpenStack entries.
OpenStack reported `hasSnapshots = false`. On a visible VM, the scoped
backup and snapshot lists were also empty. The server detail endpoint
returned HTTP 403. The VM detail exposed matching root disk IDs in its
own and its embedded server's volume lists.

An initial Terraform build checked signed synthetic records against that
live VM. A data-only apply and repeat read preserved the evidence digest.
Stale data blocked the postcondition. A disk mismatch, wrong review ID
and modified signature each prevented readiness. The test found no raw
records, private signing key or API token in the saved plan or state.

The VM disappeared before the final build could repeat the positive
case with both volume lists required. The final live lookup failed on
HTTP 404 as intended. A local HTTPS fixture verified both inventories,
a server-only disk, pending restore, stale point, missed objectives,
checksum mismatch and failed application read. These tests performed
no cloud writes or actual restore. Populated native backup results and
real application recovery remain unverified.

## Security review acceptance

On 2026-12-19, a local provider build ran the three read-only data sources
against MTN Cloud with Terraform 1.14. The combined data-only apply and
repeat plan produced stable results for a fixed activity window.

- `mtncloud_instance_exposure` reviewed a disposable G1S1 VM with one
  private NIC. MTN exposed its default group before provisioning finished,
  so the review flags an unsettled VM. Once running, all 12 rule IDs
  matched the API. A restrictive policy flagged ten permits, including
  IPv4 and IPv6 egress to all addresses. Adding those two flows to the
  review allowlist reduced the count to eight without changing any rules.
  Two peer references stayed unresolved. The strict postcondition and
  a separate wrong-project check both blocked planning.
  After destroy, Terraform tracked no managed resources. MTN returned
  HTTP 404 for the VM, private network and root disk, and all three IDs
  were absent from inventory. A lookup and a refresh of the deleted VM
  failed, leaving the previous local review state unchanged.
- `mtncloud_access_review` detected a deliberately selected pair of existing
  grants. It flagged a missing roster entry and rejected a wrong tenant.
  The test changed no role or user assignments.
- `mtncloud_privileged_activity` matched 19 events from four independent API
  pages by ID, timestamp, actor and outcome. MTN returned compact time
  offsets and a decreasing remaining count. Events without object evidence
  kept the review incomplete. Changing approvals updated the reconciliation
  lists and preserved the digest.

These observations cover the tested principal's visible configuration and
events. They cannot establish packet reachability, audit retention or the
privileges held by an actor when an event occurred.

## Tenant, placement and credential acceptance

The following checks ran separately from `make acceptance` on 2026-12-18
with Terraform 1.14.0 and a local provider build against MTN Cloud.

- A wrong tenant, disallowed principal, invalid digest, expired approval and
  unapproved CIDR each blocked a plan. One isolated private network was
  created, updated in place and destroyed. The review reported the network
  as covered or unapproved according to the policy. A denied refresh left
  the prior state intact.
- Two temporary Cypher string entries supplied synthetic values to four
  disabled credentials. Password, API key, client secret and secret key
  updates preserved the credential IDs. Changing the source alone yielded
  an empty plan. Metadata changes without a version advance and version
  rollback were rejected. The synthetic values were absent from the checked
  plan archives, plan JSON, state, backups, Terraform debug logs and diagnostics.
- Terraform destroyed all four credentials before their Cypher sources
  were deleted. The final checks confirmed absence by name, ID and Cypher
  path, empty Terraform state and removal of the network from the review.

The console returned HTTP 429 during identity verification. The provider now
retries the identity read while keeping the token unavailable to other
requests. It rechecks the placement policy before each retry. A local TLS
test covers throttled cross-tenant renewal without changing a live session.

### Disposable VM

A separate run created a private network with automatic public addressing
disabled. The placement review matched the approved network. Removing
that approval blocked the VM plan. MTN initially refused the smallest
project plan (`G1S1`) under its price policy, both with a dedicated
outbound router and after the router was removed. Terraform state and
inventory checks found no VM or disk from the refused requests. A retry
confirmed that the provider reported just the overage and guidance in
place of the repeated validation fields.

When capacity cleared, the isolated VM reached `running` with one root
disk, one private NIC, a primary IP in the approved subnet and no floating
IP. The review matched the VM's group, cloud, project, network and approval.
Withdrawing network approval blocked refresh and left the state file
byte-for-byte unchanged. Restoring approval allowed an in-place description
change. Plans after creation and update were empty. The VM and its root
disk disappeared from inventory before the private network was removed.

### Application rotation

A separate run used one enabled username/password credential, three
synthetic Cypher values and a local Apache HTTP Server bound to loopback.
Each request opened a new connection to a protected report. Successful
responses had to include the run identifier.

- Terraform supplied the same ephemeral value to `password_wo` and a
  client provisioner. Apache accepted v1 and rejected v2. After changing
  the server account and advancing the version, v2 returned HTTP 200 and
  v1 returned HTTP 401.
- For the next rotation a test helper read the credential by ID. MTN
  masks the password. The helper matched its opaque `passwordHash` against
  two temporary disabled credentials created independently with the known
  v2 and v3 values. Only a unique match selected a Cypher value for
  Apache's bcrypt password file. Publishing v3 alone left v2 working.
  Advancing `password_wo_version` to 3 switched the same credential to v3.
  The next sync reversed the HTTP results from 200/401 to 401/200.

The helper relied on an observed property of this tenant. Identical test
passwords produced matching verifiers. Apache had no native connection
to the MTN credential store in this setup.
Both rotations kept the credential ID, produced empty follow-up plans and
left no test passwords in the checked plans, outputs, state or backups.
The server exited. The credential and controls disappeared from inventory
and reads of all three Cypher paths returned 404.

## Interrupted run

The runner prints both generated names before creation and suppresses
raw test output. A forced stop may prevent Terraform cleanup. Look up
both exact names in Monitoring, verify the group ID, creation time and
empty membership against this run, then remove only the confirmed test
group. Verify both names are absent. Never sweep a tenant by prefix.
If names never printed, check credentials and catalog permissions, then
verify the six product forms against the provider. Run the focused test
locally with verbose output only in a protected environment. Treat its
output as sensitive.
