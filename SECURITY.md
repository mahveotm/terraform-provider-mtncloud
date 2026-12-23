# Reporting a vulnerability

Keep suspected vulnerabilities out of public issues, pull requests,
Terraform logs and example configurations. The project has no confirmed
private intake address in this checkout.

1. Check the [repository security page](https://github.com/mahveotm/terraform-provider-mtncloud/security).
   If **Report a vulnerability** is available, use that private form.
2. Otherwise, use a verified private maintainer contact if you already
   have one. If none is available, ask the maintainers to enable private
   reporting in a public issue **without including any details of the
   finding**. Wait for a verified private channel.
3. Privately describe the affected provider and CLI versions, expected
   behavior, impact, minimal reproduction with synthetic data and any
   known workaround. Omit tokens, credentials, customer information,
   state, plan files, backend locations and signing material.

For an exposed credential, revoke or rotate it through the issuer and
review account activity. Follow your organization's incident process.
Removing the value from a configuration does not remove it from old
plans, state snapshots or logs. For an incident affecting MTN services,
use your organization's MTN support channel as well.

For non-sensitive configuration issues see [support](SUPPORT.md).
