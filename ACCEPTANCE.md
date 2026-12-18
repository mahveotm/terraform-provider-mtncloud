# Live acceptance

Run `make acceptance` with Python 3, Terraform, Go and a dedicated test tenant.
Set either `MTN_CLOUD_TOKEN_FILE` or `MTN_CLOUD_TOKEN`. Use a short-lived
credential with catalog read and monitoring group permissions. The command
checks required field names for four products without submitting orders.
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

## Tenant, placement and credential acceptance

The following checks ran separately from `make acceptance` on 2026-12-18
with Terraform 1.14.0 and a local provider build against MTN Cloud.

- A wrong tenant, disallowed principal, invalid digest, expired approval and
  unapproved CIDR each blocked a plan. One isolated private network was
  created, updated in place and destroyed. The review reported the network
  as covered or unapproved according to the policy. A denied refresh left
  the prior state intact. VM checks stopped at plan time.
- Two temporary Cypher string entries supplied synthetic values to four
  disabled credentials. Password, API key, client secret and secret key
  updates preserved the credential IDs. Changing the source alone yielded
  an empty plan. Metadata changes without a version advance and version
  rollback were rejected. The synthetic values were absent from the checked
  plan archives, plan JSON, state, backups, Terraform debug logs and diagnostics.
  This verifies credential store operations. Consumer authentication requires
  a separate test with a real service.
- Terraform destroyed all four credentials before their Cypher sources
  were deleted. The final checks confirmed absence by name, ID and Cypher
  path, empty Terraform state and removal of the network from the review.

The console returned HTTP 429 during identity verification. The provider now
retries the identity read while keeping the token unavailable to other
requests. It rechecks the placement policy before each retry. A local TLS
test covers throttled cross-tenant renewal without changing a live session.

## Interrupted run

The runner prints both generated names before creation and suppresses
raw test output. A forced stop may prevent Terraform cleanup. Look up
both exact names in Monitoring, verify the group ID, creation time and
empty membership against this run, then remove only the confirmed test
group. Verify both names are absent. Never sweep a tenant by prefix.
If names never printed, check credentials and catalog permissions, then
verify the four product forms against the provider. Run the focused test
locally with verbose output only in a protected environment. Treat its
output as sensitive.
