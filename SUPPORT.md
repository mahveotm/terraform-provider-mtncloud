# Getting help with mahveotm/mtncloud

This community project is independent of MTN Nigeria. Check the
[verification matrix](docs/guides/support.md#support-levels) for evidence
and limitations of the operation you need. For incidents involving
credentials, access boundaries or unintended disclosure, use the
[private reporting guidance](SECURITY.md).

## Triage before retrying

- **Unexpected change after import or upgrade.** Pause applies. Compare
  the resource ID, project spelling and immutable fields with the
  [upgrade checks](docs/guides/upgrading.md). Preserve the original state.
- **Timeout after a write.** Reconcile the request against inventory and
  [recover ownership](docs/guides/recovery.md) before submitting another.
- **Quota, permission or invoice dispute.** Contact your account's MTN
  support team privately with the UTC window, request ID and affected
  project. Include observed service status. Keep these identifiers out of
  public reports.

## Report a provider bug

Search [existing issues](https://github.com/mahveotm/terraform-provider-mtncloud/issues)
before filing a report. Include the Terraform and provider versions, platform,
operation, smallest redacted configuration, expected result and actual
diagnostic. Explain whether the failure was observed live or simulated,
whether the object still exists and whether Terraform retained ownership.
Use synthetic identifiers consistently. Never attach state, saved plans,
credentials, request headers or raw traces.

For a feature request, describe the workflow, what Terraform should own,
and what happens to the underlying service and its charges on removal.
See [contributing](CONTRIBUTING.md) to propose a change.
