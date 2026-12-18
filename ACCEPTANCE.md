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
