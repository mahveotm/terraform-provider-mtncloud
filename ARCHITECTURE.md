# Provider architecture

[`mahveotm/mtncloud`](README.md) uses the
[Terraform Plugin Framework](https://developer.hashicorp.com/terraform/plugin/framework).
The [Registry manifest](terraform-registry-manifest.json) declares the plugin
protocol. [go.mod](go.mod) pins the Go toolchain requirement, framework, AWS
SDK for Go v2 and documentation generator. End users install the provider
through Terraform and do not need those build dependencies.

## Request paths

```text
Terraform CLI → internal/provider → internal/client → MTN Cloud console API
                                                 ↘ MOS S3 endpoint
```

The [console client](internal/client/client.go) appends `/api` to the
configured console URL for management requests. Password login uses
`/oauth/token`. Keep these paths aligned with the client. They do not
contain a provider release number. [Direct MOS requests](internal/client/mos.go)
use the S3 SDK, separate storage credentials and an independently configured
endpoint. See [storage access](docs/guides/mos.md) for the trust boundary.

The provider layer owns Terraform validation, planning, refresh and state.
The client handles authentication, HTTP requests and response decoding.
Separate a successful submission from workflow completion and service
readiness. Keep [live evidence and limits](docs/guides/support.md)
specific to the operation tested.

## Where to make changes

| Area | Starting point |
|---|---|
| Provider address, server and docs generation | [main.go](main.go) |
| Configuration, defaults, resource, data source and ephemeral registration | [provider.go](internal/provider/provider.go) |
| Actions | [Action registration and snapshot rollback](internal/provider/action_restore_snapshot.go) |
| Shared resource and data source configuration | [configure.go](internal/provider/configure.go) |
| Terraform values, API fields, tags and labels | [conversions.go](internal/provider/conversions.go) |
| Diagnostics and missing objects | [diagnostics.go](internal/provider/diagnostics.go) and [client errors](internal/client/errors.go) |
| API envelopes and inventory | [query.go](internal/client/query.go) and service-specific client files |
| Schema validity and registrations | [provider schema tests](internal/provider/provider_schema_test.go) |

## Lifecycle conventions

- Embed `resourceBase` or `dataSourceBase` for shared client configuration.
  Use `provisioningBase` for operations covered by the
  [monthly spending limit](docs/guides/billing.md). Check both the plan
  and the create request, including when applying a saved plan.
- Use `parseID` for positive numeric IDs stored as strings. Keep composite
  IDs, receipt IDs, names and remote references distinct. Validate import
  formats before making requests.
- For optional and computed fields, preserve configuration when the API
  omits the value. Use `mergeAPI*` helpers where appropriate. Verify that
  refresh still exposes real drift and that import reconstructs readable
  fields. Document limitations for fields the API cannot return.
- `Sensitive` controls display. Ordinary sensitive arguments, including the
  domain password and managed Cypher value, can persist in state. Terraform
  write-only arguments require `WriteOnly` and must be absent from plans
  and state. Use a version field when a secret change must trigger a write.
- Document when a change updates, replaces or is rejected. For immutable
  fields, use the appropriate `RequiresReplace` modifier or explicit plan
  logic. Check replacement against imported and older state.
- Use `handleReadError` only where a missing object is conclusive. Preserve
  state on authorization errors, ambiguous inventory and inconclusive
  responses. Use `opError` for operation failures and give a safe next
  step after an uncertain write. Check ownership before retrying or deleting.

## Catalog application evidence

The read-only tenant check returned an empty `GET /api/apps` collection.
The managed database, messaging, streaming and self-managed Kubernetes
forms were readable. Existing failed database receipts exposed
`jobExecution.process.appId` without a value, including a workflow marked
successful. A populated application link and the tier response shape are
covered by fixtures and still need confirmation on a delivered application.

Use the receipt ID, execution ID and application ID independently. A name,
a new inventory row or a task log cannot prove ownership. Compare current
membership with a separately recorded set of instance IDs. A member VM
referenced by an application workflow is ineligible for standalone removal.
Application discovery is read-only. Any future managed lifecycle must
independently establish which members were created by the order.

## Kubernetes catalog evidence

The self-managed workflow (`K8S`) and MTN Container Engine (`mks`) have
different form contracts. Keep the receipt, execution ID, cluster ID,
cluster UUID and compute server IDs distinct. Self-managed delivery needs
a structured process link, matching cluster site and cloud and individual
server placement evidence. Missing server permissions leave placement
unverified. A worker delta within reported autoscaler bounds cannot prove
the cause of a change. Never infer ownership of a node from its name.

The December 2026 read-only investigation found three `mks` layout values
(`single`, `ha3`, `ha5`). Each requires workers, including single-master
mode. Discover versions through `k8s_version` and submit the option value
when submitting the order. A displayed version can omit the package suffix.
Resolve `plan` and `worker_plan` through the catalog. The same plan names
can have different compute API IDs. Do not reuse the self-managed CNI,
virtual IP or master field mapping. No delivered managed cluster or
receipt was visible to confirm its ownership or maintenance contract.

## Test coverage

| Layer | Entry point | Coverage |
|---|---|---|
| Client and schema | `make test` | Request payloads, API responses, schema validity and unique names |
| Local lifecycle | `make test` | Terraform operations against a simulated API |
| Compatibility | `make compatibility` | Schema comparison and a state upgrade from a stable tag |
| Focused live acceptance | `make acceptance` | Read-only catalog checks and one disposable monitoring group |
| Selected live suites | `make acceptance-full` or `make acceptance-<suite>` | Compute, monitoring, security, automation and networking with JSON Lines results and deletion checks |
| Broader live acceptance | `make testacc` | Opt-in Terraform tests against the real API |

See [local testing](contributing/testing.md) for CI coverage and
[acceptance testing](contributing/acceptance-testing.md) for permissions,
scheduling and cleanup. The optional sweepers in `internal/provider/sweep_test.go`
match names across a tenant. A prefix alone cannot identify the owner of
an interrupted run.

## Adding a resource

1. Trace the request and response in `internal/client`. Confirm envelope
   keys, identity, retry behavior and deletion semantics against a fixture
   or an authorized observation.
2. Implement the schema and lifecycle in `internal/provider`. Register
   the constructor, document import support and update the
   [lifecycle audit](contributing/lifecycle-audit.md). Add a data source
   when a separate lookup is useful.
3. Add [examples and reference documentation](contributing/development.md#change-documentation).
   Reuse existing [tests](contributing/writing-tests.md) and run the
   [local checks](contributing/testing.md).

## Build, CI & release

The [development guide](contributing/development.md) covers building the
provider, installing a local binary and generating documentation. See the
[release guide](contributing/releasing.md) for tag validation and signing.

## File storage discovery

The [file storage guide](docs/guides/file-storage.md) documents read-only NFS
and SMB form discovery. The same product code can represent creation,
updates and deletion. Keep secrets out of option queries. A form response,
matching name or successful workflow cannot prove ownership of a share.
