# Local testing and CI

Run these commands from the repository root without cloud credentials.
Use [Go](../go.mod), Make, Terraform CLI, Git and golangci-lint v2.
The [test workflow](../.github/workflows/test.yml) pins tool versions.

## Check the provider

```sh
unset TF_ACC
go mod download
go mod verify
go mod tidy -diff
git diff --exit-code -- go.mod go.sum
make check
make examples
make compatibility
```

- `make check` builds the binary, runs vet, lint and race-enabled tests,
  and checks Go formatting. Use `make test` for the test suite alone.
- `make examples` checks Terraform formatting recursively and validates
  standalone example modules with a temporary provider override. Nested
  snippets can refer to resources defined elsewhere. No example is applied.
- `make compatibility` needs full Git history with tags. It builds the
  latest reachable stable release and the current checkout. A release run
  excludes its own tag. It compares provider, resource and data source
  schemas for removals, incompatible types, nesting or limits, required
  inputs, write-only changes and schema version decreases. It then upgrades
  local state for a simulated VM and network and requires an empty plan.
  Review validators and replacement rules separately. Document any
  intentional migration before changing compatibility expectations.

## Check generated documentation

Follow [development](development.md#change-documentation) to regenerate
and review any intended changes. Stage the reviewed generated pages before
running `make docs-check`. This target regenerates the pages, compares them
with the Git index and checks for new untracked pages. It runs on a clean
checkout in CI.

## Check workflows and packaging

Install ShellCheck, zizmor 1.33.1 and GoReleaser v2. Run the same workflow,
shell, packaging and vulnerability checks as CI.

```sh
go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
zizmor --offline .github/workflows
shellcheck examples/automated-provisioning/prepare.sh examples/scheduled-batch-processing/summary.sh
goreleaser check
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
```

The [vulnerability scan](../.github/workflows/vulnerabilities.yml) also runs
on Mondays at 05:23 UTC. For a real tenant, follow the separate
[acceptance guide](acceptance-testing.md). Return to [Contributing](../CONTRIBUTING.md).
