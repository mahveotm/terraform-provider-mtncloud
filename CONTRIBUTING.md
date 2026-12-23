# Contributing to mahveotm/mtncloud

Start with the [architecture](ARCHITECTURE.md) to see how the Terraform
schema, provider and MTN client fit together. Run commands from the
repository root.

| I want to… | Guide |
|---|---|
| Build the provider or change a resource | [Development](contributing/development.md) |
| Edit Registry pages, examples or guides | [Documentation sources and conventions](contributing/development.md#change-documentation) |
| Run local checks and reproduce CI | [Testing](contributing/testing.md) |
| Choose a fixture or add a regression test | [Writing tests](contributing/writing-tests.md) |
| Test against MTN Cloud or clean up an interrupted run | [Acceptance testing](contributing/acceptance-testing.md) |
| Review live coverage and known limits | [Verification matrix](docs/guides/support.md) and [dated records](contributing/verification-records.md) |
| Prepare and verify a release | [Releasing](contributing/releasing.md) |

## Before opening a pull request

- Keep the change focused. Explain the failure or use case and any impact on
  existing configurations, state, import or replacement.
- Run the [local checks](contributing/testing.md) with `TF_ACC` unset.
  Include regenerated documentation when a schema, example or template changes.
- Report what you verified locally and what you observed live. Identify
  skipped checks and explain any limits. Confirm cleanup for live tests.
- Review the diff for credentials, state, plans and raw tenant data.
  Keep those files out of commits and pull request logs.

For non-sensitive bugs, include the [reproduction details](SUPPORT.md).
Follow [security reporting](SECURITY.md) for suspected vulnerabilities.
Review the [managed resource lifecycle audit](contributing/lifecycle-audit.md)
when changing lifecycle behavior. Identify the resource owner after a
timeout, the effect of a retry and what deletion can remove. Update the
[verification matrix](templates/guides/support.md.tmpl) when the evidence
for a supported operation changes.
