# Writing tests

Start with a failure you can reproduce. Reuse an existing test or fixture
when it covers the behavior. Add the smallest regression that would catch
the failure again.

| Behavior | Starting point | What to check |
|---|---|---|
| Request or response mapping | [Client tests](../internal/client/client_test.go) | Method, path, payload, response fields and error handling |
| Provider schema | [Schema tests](../internal/provider/provider_schema_test.go) | Valid schemas and unique Terraform names |
| Terraform lifecycle | [Instance lifecycle](../internal/provider/resource_instance_test.go) | Create, refresh, update, import and destroy against a local HTTP server |
| Live API contract | [Credential acceptance test](../internal/provider/resource_credential_acc_test.go) | Identity, in-place updates, import and cleanup in a dedicated tenant |

## Reproduce a lifecycle issue locally

```sh
unset TF_ACC
go test -race -count=1 -run '^TestInstanceLifecycleWithMockAPI$' ./internal/provider
```

Check that a repeat plan is empty and a real external change produces the
expected diff. For an update, check the ID or assert the planned action.
Preserve state on inconclusive reads. For write-only fields, check saved
plans, state and diagnostics with synthetic values. Keep raw responses
and real credentials out of fixtures.

## When a live check is needed

Use `TestAcc` names and the existing [precheck](../internal/provider/acceptance_test.go).
Use [accName](../internal/provider/acc_helpers_test.go) for disposable names.
Check inventory before creating anything and confirm removal by identity
after Terraform destroys it. Review [sweeper coverage](../internal/provider/sweep_test.go)
for listable resources. Never assume an object belongs to a run from its prefix.

Follow the [acceptance guide](acceptance-testing.md) before running live.
Report which observations came from the API, a local fixture or a traffic
probe. A successful provisioning request alone cannot confirm connectivity.
