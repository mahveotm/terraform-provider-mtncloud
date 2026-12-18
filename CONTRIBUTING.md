# Contributing

Thanks for contributing to `terraform-provider-mtncloud`.

## Before you start

Read [ARCHITECTURE.md](ARCHITECTURE.md). It defines the layering (provider →
client → API), the shared helpers you must reuse, and the conventions every
resource follows. PRs that re-implement boilerplate already in `configure.go`,
`conversions.go`, `diagnostics.go`, or `client/query.go` will be asked to use them.

## Adding a resource or data source

Follow the **"Adding a resource — checklist"** in ARCHITECTURE.md. In short:

1. Client method(s) in `internal/client/<area>.go` using the `query.go` generics.
2. `resource_<x>.go` embedding `resourceBase`; `data_source_<x>.go` embedding
   `dataSourceBase`.
3. Register the `New*` constructors in `internal/provider/provider.go`.
4. Add `examples/` `.tf`, then `make docs`.
5. Add a client unit test, an `*_acc_test.go` (model it on
   `resource_credential_acc_test.go`), and a sweeper entry in `sweep_test.go`.

## Local workflow

```sh
make check      # build + vet + golangci-lint + unit tests + gofmt — must pass
make compatibility  # compare schemas and upgrade local state from the latest stable tag
make docs       # regenerate docs/ from schema + examples (CI fails if stale)
make testacc    # acceptance tests — needs MTN_CLOUD_TOKEN (tokens expire ~hourly)
make install-local   # install the provider for manual terraform testing
```

## CI and releases

Run these checks from the repository root with ShellCheck and Zizmor 1.33.1
on your path. Leave `TF_ACC` unset. These checks need no cloud credentials.

```sh
go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
zizmor --offline .github/workflows
shellcheck examples/automated-provisioning/prepare.sh examples/scheduled-batch-processing/summary.sh
goreleaser check
```

The Go vulnerability scan runs on pull requests, pushes to main and Mondays
at 05:23 UTC. A release tag must be a `v` followed by a semantic version,
such as `v1.2.3` or `v1.2.3-rc.1`. The release workflow runs the full CI
suite on the tagged commit before the publishing job can access signing
secrets. Only that job has permission to write repository contents.

### Schema and upgrade checks

Run `make compatibility` with Terraform on your path and a full Git history
including release tags. CI runs this check on PRs, pushes to main and before
signing. It builds the highest stable `vMAJOR.MINOR.PATCH` tag reachable from
HEAD and the checkout from source. A release run excludes its own tag.

- **Schema** compares Terraform's JSON schemas for provider configuration,
  resources and data sources, including nested fields. It reports removals,
  incompatible types or nesting, tighter item limits, newly required inputs,
  lost configurability, write-only changes and schema version decreases.
- **Upgrade** applies the tagged build to a local mock VM and network. The
  checkout must refresh that same state and produce an empty plan. Terraform
  uses temporary plugin overrides and local state with no cloud credentials.

Schema JSON cannot describe every validator or replacement rule. The upgrade
test covers the shared VM and network fixture. For an intentional break,
review the affected paths and document the migration before changing the
compatibility expectations.

## Conventions that reviewers check

- New resources reuse the shared seams (`resourceBase`, `parseID`,
  `handleReadError`, `opError`, the client generics).
- Write-only secret fields are `Sensitive` and never read back from the API.
- Optional+Computed fields use `mergeAPI*` to avoid perpetual diffs.
- Immutable fields use `RequiresReplace()` and say so in their description.
- `docs/` is regenerated and committed; `make check` is green.

## Commit & PR

- Keep PRs focused; one resource (or one concern) per PR where practical.
- CI must be green: build, vet, lint, unit tests, gofmt, and the docs-drift check.
