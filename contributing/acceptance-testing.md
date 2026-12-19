# Live acceptance testing

Use a dedicated MTN Cloud test tenant. The [local checks](testing.md)
need no cloud credentials. Both commands below can change real infrastructure.

| Command | Live scope | When to use it |
|---|---|---|
| `make acceptance` | Read eight catalog forms and manage one empty monitoring group | Routine live verification |
| `make testacc` | Enable the Go acceptance suite across packages with `TF_ACC=1` | Broader testing after reviewing resource, permission and cost requirements |

## Run the focused check

From the repository root, use Python 3, Go and Terraform CLI. Confirm the
target tenant and endpoint. Use a short-lived credential with catalog read
access and permission to list, create, update and delete monitoring groups.
Choose one token source. For a protected file, run the command below with
the path replaced by your local path.

```sh
unset TF_ACC MTN_CLOUD_TOKEN MTN_CLOUD_USERNAME MTN_CLOUD_PASSWORD
MTN_CLOUD_TOKEN_FILE=/path/to/test-token make acceptance
```

Alternatively, supply `MTN_CLOUD_TOKEN` from a secret manager with
`MTN_CLOUD_TOKEN_FILE` unset. Never commit a token or paste it into logs.

The [runner](../scripts/acceptance.py) enables the catalog check and selects
[TestAccMonitoringGroupResource](../internal/provider/resource_monitoring_group_acc_test.go).
It limits Go execution to 12 minutes and filters raw output.

1. The test prints two generated names, then checks that each catalog form
   contains exactly one plan, product-specific version or engine field,
   networks field and volumes field. It submits no orders.
2. It verifies that neither name exists, creates one empty group, changes
   `min_happy` from 1 to 2, renames the group in place and checks import.
3. Terraform destroys the group. The test checks the inventory again for
   both names. Success prints `Catalog fields, monitoring lifecycle, import and cleanup verified.`

This command creates no VMs, disks or addresses. It cannot establish service
pricing, successful catalog delivery or packet reachability. See the
[verification matrix](../docs/guides/support.md) for coverage and
[verification records](verification-records.md) for separate live exercises.

## Run a broader test

Inspect the selected test and its cleanup first. Use an isolated tenant
with sufficient quota and approval for the resources involved. To run only
the [credential test](../internal/provider/resource_credential_acc_test.go)
with a test token already configured, use a scoped command.

```sh
TF_ACC=1 go test -race -count=1 -run '^TestAccCredentialResource$' ./internal/provider
```

The [Makefile](../Makefile) gives `make testacc` a 120-minute Go test
timeout. It can create billable resources. Its output does not pass through
the focused runner's filter. Keep logs and Terraform state private.

## GitHub Actions

The [Live acceptance workflow](../.github/workflows/acceptance.yml) runs
the focused command on `main`. Configure the `mtn-acceptance` environment
with deployment protection restricted to `main` and its own
`MTN_CLOUD_TOKEN` secret. Use a dedicated test credential and configure
reviewers as appropriate.

Run it manually first. To enable scheduled runs on Tuesdays at 04:17 UTC,
set the repository variable `MTN_LIVE_ENABLED` to `true`. Runs are serialized
and the job timeout is 20 minutes.

## Interrupted run

A forced stop can prevent cleanup. For the focused check, use the two
printed names to find the group in Monitoring. Verify the ID, creation
time and empty membership against this run. Remove only the confirmed
test group, then check that both names are absent. Never sweep a tenant
by prefix.

If no names appeared, check the build, token source and permissions.
If the catalog check failed, compare all eight forms with the field
mapping in the [Go test](../internal/provider/resource_monitoring_group_acc_test.go).
Use verbose output only in a protected environment. Treat it as sensitive.
