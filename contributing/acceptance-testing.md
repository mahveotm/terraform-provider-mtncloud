# Live acceptance testing

Use a dedicated MTN Cloud test tenant. The [local checks](testing.md)
need no cloud credentials. Run live checks from the repository root with
Go, Python 3 and Terraform CLI. Confirm the tenant, endpoint, permissions
and costs first. Avoid production credentials and keep raw logs private.

## Choose the scope

| Make target | What runs | Live changes |
|---|---|---|
| `catalog-check` | Verify ten catalog forms over HTTPS with GET requests only | Read-only |
| `acceptance` or `acceptance-monitoring` | Catalog fields and monitoring lifecycle | One empty monitoring group |
| `acceptance-compute` | Check inventory for unique positive IDs, or verify a specific VM and network | Read-only |
| `acceptance-security` | Create, update description, import and destroy | One disabled synthetic credential |
| `acceptance-automation` | Create, change cron, rename, import and destroy | One execute schedule with no attached jobs |
| `acceptance-networking` | Create, check activation, import and destroy | One unattached security group in the selected project |
| `acceptance-full` | Compute, monitoring, security, automation and networking in sequence | The above resources, one at a time |

No selected suite orders catalog products or provisions a VM, disk or
public address. Check pricing and quotas with MTN for the chosen services.
Only the monitoring suite is scheduled. Other writes require an explicit
`MTN_ACCEPTANCE_WRITES=yes` for the runner, including the full suite.

## Run locally

Set one token source with a short-lived credential. The token needs read
permissions for the relevant inventory and create, read, update and
delete permissions for the objects in the selected lifecycle.

```sh
unset TF_ACC MTN_CLOUD_TOKEN MTN_CLOUD_USERNAME MTN_CLOUD_PASSWORD
export MTN_CLOUD_TOKEN_FILE=/path/to/test-token
make catalog-check
make acceptance
make acceptance-compute
MTN_ACCEPTANCE_WRITES=yes make acceptance-security
MTN_ACCEPTANCE_WRITES=yes make acceptance-automation
```

Alternatively, supply `MTN_CLOUD_TOKEN` from a secret manager with
`MTN_CLOUD_TOKEN_FILE` unset. Never commit a token or paste it into logs.

The default compute check accepts an empty inventory. To verify placement,
set both `MTN_ACCEPTANCE_INSTANCE_ID` and `MTN_ACCEPTANCE_NETWORK_ID` to
positive numeric IDs of an authorized fixture. The VM stays untouched.
To run networking or the full suite, choose an existing test group and
project explicitly. Unset the optional fixture IDs for inventory mode.

```sh
export MTN_CLOUD_GROUP='your-test-group'
export MTN_CLOUD_RESOURCE_POOL='your-test-project'
MTN_ACCEPTANCE_WRITES=yes make acceptance-networking
MTN_ACCEPTANCE_WRITES=yes make acceptance-full > "$HOME/acceptance.jsonl"
```

Keep reports outside version control. The [runner](../scripts/acceptance.py)
allows 12 minutes of Go test time per suite. Each JSON line has a run ID,
suite and an event. Generated names appear before creation. The first
state check records the created ID. After Terraform destroys the object,
an independent API lookup must confirm absence at that ID. A passing
monitoring check also confirms that neither group name remains.

A final status of `passed` confirms that the selected test completed.
Missing prerequisites are `blocked`, a test or cleanup failure is `failed`,
and unrun suites after an interruption or failure are `skipped`.
Anything other than a complete pass exits nonzero. A full run stops at
the first unsuccessful suite. The runner checks required environment variables before starting any suite.

## Monitoring and catalog coverage

The [catalog check](../internal/client/catalog_acc_test.go) accepts only
HTTPS GET requests to catalog listing and product detail paths. It checks
that each enabled workflow has the expected placement and product fields
exactly once, including separate layouts for self-managed Kubernetes and
Container Engine. It does not submit orders or validate dynamic choices.

Monitoring and full runs require the catalog check to pass before creating
the group. [TestAccMonitoringGroupResource](../internal/provider/resource_monitoring_group_acc_test.go)
creates one empty group, changes `min_happy`
from 1 to 2, renames the group in place and checks import before cleanup.
These checks cannot establish successful delivery or packet reachability.
See the [verification matrix](../docs/guides/support.md) and
[verification records](verification-records.md) for separate exercises.

## GitHub Actions

The [Live acceptance workflow](../.github/workflows/acceptance.yml) runs on
`main`. Configure the `mtn-acceptance` environment with deployment protection
restricted to `main`, reviewers as appropriate and its own `MTN_CLOUD_TOKEN`
secret. For networking set environment variables `MTN_ACCEPTANCE_GROUP` and
`MTN_ACCEPTANCE_RESOURCE_POOL`. The two optional compute fixture variables
use the same names as local runs.

Manual runs default to the GET-only catalog check. Clear `catalog_only`
to run the selected suite. Check `allow_writes` to authorize
writes beyond monitoring. To enable monitoring on Tuesdays at 04:17 UTC,
set the repository variable `MTN_LIVE_ENABLED` to `true`. Runs are serialized.
The job timeout is 20 minutes for one suite and 75 minutes for a full run.

## Interrupted run

On a local interrupt, let the runner finish the active test and its
cleanup. The runner reports `interrupted` and stops before the next suite.
A hard stop or CI cancellation can still prevent cleanup. Check the exact
generated names and ID against the creation time, project, membership and
attachments. Remove only the confirmed test object. Verify absence by ID
and all generated names. Never sweep a tenant by prefix.

If no names appeared, check the build, token source and permissions. If
the catalog check failed, compare all ten forms against the Go test.
Use verbose output only in a protected environment.

## Direct Go tests

The [Makefile](../Makefile) also exposes `make testacc`, which enables
`TF_ACC=1` across packages with a 120-minute timeout. Direct Go tests
bypass runner gates, filtering and suite selection. Review each test
first and authorize any billable resources separately.

To run only
the [credential test](../internal/provider/resource_credential_acc_test.go)
with a test token already configured, use a scoped command.

```sh
TF_ACC=1 go test -race -count=1 -run '^TestAccCredentialResource$' ./internal/provider
```
