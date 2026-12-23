# Live verification records

These dated observations came from separate exercises in a test tenant.
The [verification matrix](../docs/guides/support.md) summarizes coverage.
The [acceptance guide](acceptance-testing.md) lists the repeatable suites.

## 2026-12-23 — Pre-release checks based on 9419905

Terraform 1.14 installed signed v0.6.5 from the Registry and created one
private network. The baseline plan, upgrade to a local snapshot of 9419905
and independent import each returned exit code 0 with `-detailed-exitcode`.
After the candidate destroyed the network, its ID returned 404 and the
original 14 network IDs matched. This exercise covered one network.

GoReleaser built 12 unsigned archives. Checks covered the manifest, archive
digests, ZIP integrity, binary names and Unix execute permissions. A clean
filesystem mirror install on macOS amd64 read the live group inventory.
Other platforms were inspected only. Publication, signature verification
and Registry installation of v0.7.0 remain separate release checks.

Two disposable web VMs were imported into isolated v0.6.5 state. Both
v0.6.5 and the combined snapshot proposed replacing both VMs solely for
`create_backup = false` because the imported value was null. The saved-plan
checker rejected the candidate's destroy-first plan. Omitting that argument
produced clean plans on both versions, including a fresh mirror upgrade.
No import rehearsal plan was applied.

After teardown, a separate Terraform 1.14 rehearsal against the simulated
API imported a VM with v0.6.5. That import omitted both shutdown and expiry
intervals despite positive values in the API. Adding them proposed VM
replacement before the fix. The updated provider blocked that plan and
rejected explicit true, false and unresolved backup arguments with no
recorded value. Omitting the unrecorded settings produced a clean plan.
The new guard has not been retested on a live VM.

With the recovery changes, a local proxy dropped successful MTN responses
for a disposable monitoring group. One create reached MTN. Importing its
verified ID produced a clean plan. After a lost update response, Terraform
retained the ID and previous threshold. Refresh observed the new threshold
and reversing the change planned an in-place update. One delete reached
MTN. A subsequent read returned 404, refreshing stale state removed the
group and an independent inventory check matched the baseline.

Before the failover exercise, both account price fields matched the
respective sums across 58 server invoices. Individual prices matched the
119-invoice December view. MTN returned 15 fractional digits. The provider
rejected that precision for a configured limit, which accepts up to six.
Rounding the limit down to six places blocked a network plan. Rounding up
allowed it. A zero limit and a currency mismatch also blocked planning.
No billing plan was applied.

### Temporary HTTP listener and two private backends

An exact random hostname selected the test pool. Two unmatched probes
returned 503. The baseline returned 12 HTTP 200 responses, six per backend,
with distinct Apache and Nginx page hashes. The HTTP monitor used a
six-second delay, three-second timeout and two retries.

The client opened fresh connections with a four-second timeout and waited
half a second between completions and the next request. Of 153 matched
probes during the drill, 74 returned Apache HTTP 200, 67 returned Nginx
HTTP 200 and 12 timed out. Each stop produced six timeouts interleaved
with successful responses.

| Stopped VM | First of 14 consecutive survivor responses after stop request | First returning backend probe after start request |
|---|---|---|
| Nginx | 36.68 s | 37.90 s |
| Apache | 36.68 s | 32.59 s |

Times refer to probe starts. Neither restart produced a sampled timeout.
The samples cover static pages and cannot measure continuous downtime,
session persistence or application transactions.

The post-recovery plan was clean. Teardown requested release of the public
address and a fresh read confirmed an empty VIP binding. Neither the VM
nor the network pool inventories showed the address. MTN denied the
dedicated floating IP inventory with HTTP 403, so an unassigned allocation
could not be independently ruled out. The load balancer inventory returned
to empty. Both VM and disk pairs returned 404 twice. VM and disk inventories
matched their baselines. Both VM invoices were still estimates.

All ten visible projects refused an isolated security group on quota.
The 22 group IDs were unchanged. The test network offered IPv4 only.
Fresh rule synchronization, UDP delivery and IPv6 enforcement remain
unverified. There were no eligible independent block storage servers.

## 2026-12-23 — Lifecycle review and onboarding

The [lifecycle audit](lifecycle-audit.md) covers the 55 managed resources
in scope. Terraform 1.14 installed the signed v0.6.5 package selected by
the README. Both that package and the local candidate returned the same
group inventory without proposing managed changes. A separate plan
rejected a mismatched tenant and the correctly scoped read succeeded.

A temporary manual backup job with no sources passed creation, a retention
change from two to three and a clean repeat plan. A private network and
router without an external gateway also converged to a clean plan. After
teardown all three IDs returned 404 and the inventories matched their
baselines.

Rate-limit simulations reproduced unsafe retries after a backup source
assignment or a disk attachment, and a router delete replay without a
new peering check. The corrected tests allowed only one delete request.
A GET-only live check confirmed an earlier test disk was absent from
detail and inventory. The tenant still offered no eligible block storage
servers. Resize, attachment and snapshot writes were not tested live.

The S3 fixture returned both an HTML gateway 404 and a structured
`NoSuchKey` response. Only the latter confirmed object absence. There
were no existing MOS credentials for a live write test.

The combined local race suite covered 6,028 of 13,865 Go statements
(43.48%). Ten of 212 files had no covered statements. The coverage
summary in CI uses the same profile and excludes live acceptance runs.

## 2026-12-23 — Saved plans, retries and operational reads

The optional replacement checker ran against Terraform 1.14 saved plans
for an imported network. It rejected a forced destroy-first replacement
and a project move. It allowed a create-first plan and a standalone
destroy plan. Zero spending and Terraform's destruction protection each
rejected replacement in separate checks. No network plan was applied.
Direct apply bypasses the checker.

### Floating IP retries and statement coverage

Two uncached local runs of `go test -count=1 -coverprofile=coverage.out ./...`
passed with Terraform 1.14.0. On the reviewed starting tree, 5,960 of
13,846 statements ran (43.04%). With only the floating IP safeguard and
its regression test, 5,976 of 13,855 ran (43.13%). Both profiles contained
212 files. Files with no covered statements fell from 12 to 11. These
figures exclude live probes and code in other packages exercised indirectly.
The remaining uncovered client files include object storage, schedules,
messaging and database operations. Prioritize object deletion and
interrupted workflow recovery when those services are available.

A simulated rate limit followed by an address change previously produced
two detach requests. The focused regression passed under the race detector
with one request. The client now verifies the VM's container and external
address before each attach or detach attempt. A transport limited to GET
requests rejected the stale VM operation at the live 404 for a deleted
test VM. Neither test VM remained in inventory. No live address was
attached, detached or reassigned.


### Inventory reconciliation

The filtered catalog list matched 69 security group receipts. A separate
lookup matched one receipt by ID and status. A three-hour closed interval
on December 22 returned 24 visible events. Event IDs, actors and outcomes
matched the API. Both price fields and the estimate flag matched all
119 December invoices. The two VM invoices were still provisional.

An empty, unscheduled backup job appeared in an exact-name lookup with
the expected ID. The repeat plan was clean. After deletion the job returned
404 and inventory matched the empty baseline. No backup was executed.
Application, backup, backup result, restore and certificate lists were
still empty.

### Active monitoring and automation

An isolated HTTP check timed out and opened an incident. Terraform
changed the URL to a reachable endpoint. MTN reported success, group
health rose from zero to one and the incident closed automatically.
The last error still described the previous timeout after recovery.
No alert contacts were subscribed.

The gateway denied an inline echo task with HTTP 403. A local comment-only
task and an operation workflow both completed via MTN's API. The check,
group, task, workflow and manual job matched their data-source IDs and
repeat plans were clean. All five returned 404 after teardown. Six
inventories matched their original ID sets. Incident and execution history
remained. This exercise did not verify guest execution, a scheduled job
or notification delivery.

## 2026-12-23 — Running prices and archive registration checks

All 145 invoices, 58 December instance summaries, 58 December server
invoices and the monthly account summary matched MTN for both price
fields. All 60 zero running prices remained zero. The API returned no
missing running prices, so a local test verified that missing values
produce null. A limit between the account's running and total prices
blocked provisioning during planning. No billing test created resources.

A temporary empty private archive retained its backing registration ID
through import, a refresh from older state containing just the registration
name, and a description update. A local copy of state with a different
registration ID caused refresh and saved update and destroy plans to fail
against the live API. The actual registration was unchanged. A simulated
rate limit followed by reassignment blocked the second delete attempt.

With the original state, clearing the description produced a clean plan.
After deletion the archive returned 404. Both inventories matched the
original three archives and three storage registrations.

## 2026-12-23 — Security group synchronization review

All ten visible projects rejected security group creation because of quota.
Inventory remained unchanged at 22 groups. Importing a legacy rule returned
a null `cloud_synced`. Refresh-only plans used a synthetic catalog identity
in a local copy of the import against the live group API. A matching cloud
UUID returned true. An unmatched prefix returned false with a pending
synchronization warning. Neither plan was applied. These checks did not
exercise a new catalog rule or clearing a group description.

## 2026-12-23 — Billing reconciliation and project replacement review

Terraform matched all 145 visible invoice IDs, currencies, estimate flags
and `totalPrice` amounts. The December resource view matched all 58 instance
invoices and the account view matched the monthly summary.
Across 58 server invoices, the sums of `totalPrice` and `runningPrice`
matched their respective account fields independently. The ten
line items for the two test servers added up to their `runningPrice`.
The last item ended more than five hours before the VM end times. Both
invoices were still estimates. The final charge and MTN's calculation
of `totalPrice` remain unverified.

A live network import produced a clean plan with matching configuration.
Deferring the project name until apply proposed replacement. After the
guard was added, Terraform rejected that plan and omitting the expression
restored the clean plan. A zero spending limit blocked a move to another
project and a higher threshold allowed the replacement plan. No network
change was applied.

## 2026-12-23 — Stabilization and load balancer failover

After a runner interruption, both test VMs imported with clean plans,
including their shutdown and expiry intervals. The first set of 16 HTTP
requests split evenly between Apache and Nginx. After stopping Nginx,
Apache answered all 12 probes. After restarting Nginx, each backend
answered six. Repeating the drill with Apache stopped sent all 12 to
Nginx. Restarting Apache restored the six-six split.

The listener matched a random test path. Distinct 404 responses identified
the backends and the unmatched control returned 503. Sampling began 32
seconds after each confirmed stop and 38 seconds after each restart.
The exercise did not measure downtime or verify application health.

A project network, a domain and an empty archive bucket imported with
clean plans. MTN omitted the domain FQDN, so the configured name could
not be independently confirmed. The archive registration stayed intact.
A security group accepted an empty description and an update. An inventory
timeout interrupted that run and quota blocked a repeat. Clearing the
description and verifying the UDP rule's sync status still need a live run.

The public address was released. The policy, listener, members, health
monitor, pools and load balancer were deleted. A subsequent inventory
check confirmed the load balancer was absent. Both VMs, both disks, the
security group, network, domain and archive bucket returned 404 and were
absent from inventory. Both instance invoices recorded end times, but the
estimated totals differed from the reported `totalPrice` fields.

## 2026-12-22 — Billing and spending controls

Terraform matched direct MTN reads for all 133 visible invoice IDs and
decimal amounts. Three account summaries covered three separate months.
The December views included 52 instance summaries and 52 server invoices.
Neither view supplied project IDs. A project filter excluded unattributed
rows and preserved the missing attribution count. A single-resource
query matched its reference ID. A second plan was empty. An absent month
failed the summary lookup.

A zero limit blocked 15 resource types in live plans, including a MySQL
order. A currency mismatch also blocked creation. With a higher limit,
a saved plan created one unattached security group. Restoring the zero
limit allowed a no-change plan and deletion. The group was absent by
inventory and its ID returned HTTP 404. No billable catalog order was sent.
A second saved plan used an ephemeral limit. Lowering that limit to zero
before apply blocked creation and left no matching group. Negative limits
and missing tenant bindings failed configuration. Stale costs and equality
at the threshold were tested locally.

## 2026-12-19 — VM recovery protection

The pre-protection provider created a disposable G1S1 VM on an isolated
private network. The development build produced an empty upgrade plan.
Enabling the block changed only the VM state in place. The next plan was
empty without a challenge or receipt files. The compute acceptance suite
confirmed placement on the selected network.

The runner used a temporary Ed25519 key and synthetic backup and drill
records scoped to the actual tenant, project, VM and disk. This exercised
the deletion decision. The separate PostgreSQL restore exercise below
tested application recovery.

Missing or expired evidence, a missing or mismatched challenge, stale
data, a missed restore objective, incorrect volume coverage, a failed
application read, a same-VM drill and an altered signature blocked plans.
Removing the resource or weakening its policy did not bypass verification.
After saving valid plans, changing the evidence blocked destroy,
replacement (including `-replace`) and policy removal during apply. The
original VM and disk remained present. Checks found no token, signing key,
challenge or raw receipts in the current state or saved plan JSON.

A valid review allowed a destroy-first replacement. The new VM had a
different ID and root disk, retained the policy and rejected the old VM's
records. The final build planned a metadata edit without a challenge,
blocked a saved forced replacement after withdrawal of the drill record
and blocked a saved destroy after expiry of the backup record.

Fresh records for the replacement allowed teardown. Both VM IDs, both
disk IDs and the private network ID returned HTTP 404 and disappeared
from inventory. The test state contained no managed resources.

The live compute, monitoring, security and automation suites passed.
The full run stopped at networking. MTN reported HTTP 400 for exhausted
security group quota. No attempt returned a group ID or left a matching
group in inventory. The other suites confirmed removal by ID of the
monitoring group, disabled credential and schedule.

## 2026-12-19 — Acceptance suites, upgrades and deployment reviews

All five suites passed individually and in sequence. The integrated run
verified all ten catalog forms before the monitoring lifecycle. Compute checked
inventory and placement on a temporary VM. A separate interrupted run
completed monitoring cleanup before exiting. Security group quotas
blocked networking in two projects. The full run succeeded in another
project. Independent lookups confirmed removal of the monitoring group,
disabled credential, execute schedule and unattached security group.

State created with the signed v0.6.4 release produced empty plans with
the development build for a private VM, imported settings, a disabled
power schedule and assignment, a credential, a security group and rule,
and a private load balancer with its pool and listener. The rule reported
pending synchronization. Migrating the credential to a write-only password
kept its ID and removed the old and new values from current state. The
storage registration migration used a local fixture. The temporary
infrastructure, including the VM and disk, was removed.

The tenant and access reviews rejected missing approvals and roster
entries. The rotation example retained the credential ID across two
Cypher versions. Neither synthetic value appeared in saved plans or
state. The credential and both temporary Cypher entries were removed.

A follow-up run after the recovery exercise below checked signed synthetic
records against a new live VM and root disk. Matching evidence passed.
The example rejected a disk mismatch and a stricter recovery time limit.
Exposure review found ten unexpected permits and two unresolved findings.
Both strict exposure and combined readiness checks blocked promotion.
A successful combined result used simulated data. No backup was restored.

## 2026-12-19 — Catalog contracts and file storage

The independent `make catalog-check` passed for all ten order products.
The check used HTTPS GET requests restricted to catalog listing and
detail paths. The monitoring lifecycle was not run.

Separate GET requests found both file storage workflows enabled. Neither
product appeared in the 40 visible inventory receipts. A local Terraform
plan containing only the [discovery examples](../docs/guides/file-storage.md)
used a GET-only build. All ten requests returned HTTP 200. NFS exposed
eight named fields and SMB exposed ten. For both products, the three
client update choices matched direct API reads with and without the
checkbox dependencies. No export was ordered, mounted, updated or deleted.

The tenant's pricing and policy reads previously returned HTTP 403.
Budget inventory and available plans could be read, but neither supplied
an order quote or effective spending allowance. The provider's opt-in
price requirement is a local safeguard. Its behavior was tested with
simulated requests.

## 2026-12-19 — PostgreSQL application recovery

The standalone verifier captured four synthetic transfers (eight postings)
from PostgreSQL 16 on a private G1S1 VM. The runner kept the custom-format
archive and signed capture outside MTN. MTN rejected simultaneous VMs under
the test tenant's price policy. The source VM, disk, network and router were
removed before the target VM was provisioned. The second VM used a different
disk, network and router in the same project.

MTN returned HTTP 403 for an inline task. This run used a temporary
instance-targeted adapter with MTN URL tasks, pinned to reviewed commits
on a temporary public branch. The scripts contained only test logic and
synthetic data. The runner kept credentials and signing material private.
Do not publish customer data or real archives. The
[reusable adapter](../examples/disaster-recovery-drill/adapter.py) uses
private SSH. Its transport was simulated during local testing.

Both PostgreSQL servers reported loopback-only listening. On the target,
`pg_restore` loaded a fresh database and the HTTP application verified
the transfers, balances, timestamp and ledger digest. The verifier measured
14.79 seconds from the latest transaction to capture sealing and 843.39
seconds from sealing to the validated response, including provisioning and
task cleanup. Terraform rounds these observations up to 1 and 15 minutes.
These are single-run observations for a small test ledger.

Terraform verified the signatures and refused the deleted source with HTTP
404. A modified signature failed before inventory lookup. A positive review
used two real local PostgreSQL 16.16 clusters and a simulated MTN HTTPS API.
Separate local application checks rejected a missing transaction and a
one-kobo discrepancy. The exercise covered logical application recovery.
Native backup results, whole-machine recovery and site failover remain
unverified.

Both Terraform states ended with zero managed resources. MTN returned
HTTP 404 for both VMs, root disks, routers and networks. Their IDs were
absent from inventory. All four private tasks and four execution jobs
were removed and verified by ID. The temporary branch was deleted and
its remote ref was absent. Published Git objects may remain accessible.

## 2026-12-19 — Recovery readiness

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

## 2026-12-19 — Security reviews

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

## 2026-12-18 — Tenant, placement and credentials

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
