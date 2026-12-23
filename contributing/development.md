# Developing the provider

Use the Go version in [go.mod](../go.mod), Terraform CLI 1.14 or later,
Python 3 and Make. Check out the full Git history with tags for compatibility
testing. Run commands from the repository root.

```sh
unset TF_ACC
go mod download
make build
make test
```

For manual development, `make install-local` installs the binary under
version `0.1.0` in your user plugin directory. Use `version = "= 0.1.0"`
only in a separate local test configuration. The [example checks](testing.md)
use temporary overrides and need no installation.

## Test a local build

Use `make examples` to validate configurations locally without credentials.
The review examples work with the published version selected by their
provider requirements. To test changes in this checkout, a temporary
override can substitute a local binary for that version.

The following optional plan reads a live tenant. Obtain authorization,
[configure credentials](../docs/guides/getting-started.md) and prepare the
[exposure review inputs](../examples/vm-exposure-review) first. Skip
`terraform init` with the override and keep it scoped to the test shell.

```sh
(
  set -eu
  work=$(mktemp -d)
  trap 'rm -rf "$work"' EXIT
  go build -o "$work/terraform-provider-mtncloud" .
  export TF_CLI_CONFIG_FILE="$work/dev.tfrc"
  printf 'provider_installation {\n  dev_overrides {\n    "mahveotm/mtncloud" = "%s"\n  }\n}\n' "$work" > "$TF_CLI_CONFIG_FILE"
  terraform -chdir=examples/vm-exposure-review validate
  terraform -chdir=examples/vm-exposure-review plan -input=false -var-file=/secure/review.tfvars
)
```

## Change a resource or data source

1. Trace the value from configuration to request, response, refresh and
   import. Check whether the API returns it and what happens when it changes.
2. Use the [client helpers](../internal/client/query.go) for API calls.
   Embed `resourceBase` or `dataSourceBase` and register new constructors
   in [provider.go](../internal/provider/provider.go).
3. Reuse `parseID`, `handleReadError`, `opError` and the `mergeAPI*` helpers.
   Preserve configured values when an optional and computed field is absent
   from the API. Mark immutable attributes with `RequiresReplace()` and
   describe replacement. Mark write-only secrets sensitive and keep them
   out of state.
4. Follow the [architecture checklist](../ARCHITECTURE.md#adding-a-resource)
   and [test writing guide](writing-tests.md). Check import and refresh
   against existing state.

## Change documentation

Edit schema descriptions, [examples](../examples) or [templates](../templates).
The [first plan](../examples/provider/provider.tf) defines the published
provider requirement for runnable examples. Reuse it with
`{{ tffile "examples/provider/provider.tf" }}` in guides. Keep the README
block identical. Set `required_version` to the CLI minimum for each module.
Distinguish published features from work on the default branch.

Use relative `.md` links between Registry pages. Use `#heading` within a
page. The Registry can return **Page Not Found** for relative links like
`other.md#heading`. Link to the page without the fragment instead.
Include prerequisites, expected results and cleanup in walkthroughs. Label billable operations,
replacement, ownership limits and any values persisted in state. Keep
historical evidence separate from instructions for the current version.

For the verification matrix, edit [support.md.tmpl](../templates/guides/support.md.tmpl).

The shared templates for [managed resources](../templates/resources.md.tmpl),
[data sources](../templates/data-sources.md.tmpl),
[ephemeral resources](../templates/ephemeral-resources.md.tmpl) and
[actions](../templates/actions.md.tmpl) group pages
by service. A template under `templates/resources/` overrides the shared
layout for that resource.

- Start with the schema description and a Terraform example under
  `examples/<kind>/mtncloud_<name>/`. Keep credentials out of examples.
- For managed resources, explain replacement, deletion and any downtime
  under **Lifecycle**. Keep the generated schema and end with **Import**.
  Include an `import.sh` example or state why import is unsupported.
- For lookups and ephemeral resources, explain how to use the result and
  what it cannot establish under **Using the result**. Keep the schema last.
- For actions, include `action.tf`, required confirmations, the effects of
  invocation and how to verify completion before retrying.

[main.go](../main.go) pins the CLI downloaded by `tfplugindocs`. Use a CLI
that exposes every registered type, including actions. Regenerate the
Registry pages and review both changed and new files.

```sh
make docs
python3 scripts/check_docs.py
make examples
git status --short -- docs
git diff -- docs
```

Include the generated pages with their sources. Contributor guides live in
`contributing/` and are edited directly. Continue with [local checks](testing.md).
