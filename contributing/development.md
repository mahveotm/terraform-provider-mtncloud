# Developing the provider

Use the Go version in [go.mod](../go.mod), Terraform CLI and Make. Check
out the full Git history with tags for compatibility testing. Run commands
from the repository root.

```sh
unset TF_ACC
go mod download
make build
make test
```

For manual development, `make install-local` installs the binary under
version `0.1.0` in your user plugin directory. Use the
[local version constraint](../README.md#local-development) in a separate
test configuration. The [example checks](testing.md) use temporary overrides
and need no installation.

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
4. Follow the [architecture checklist](../ARCHITECTURE.md#adding-a-resource--checklist)
   and [test writing guide](writing-tests.md). Check import and refresh
   against existing state.

## Change documentation

Edit schema descriptions, [examples](../examples) or [templates](../templates).
For the verification matrix, edit [support.md.tmpl](../templates/guides/support.md.tmpl).
Regenerate the Registry pages and review both changed and new files.

```sh
make docs
git status --short -- docs
git diff -- docs
```

Include the generated pages with their sources. Contributor guides live in
`contributing/` and are edited directly. Continue with [local checks](testing.md).
