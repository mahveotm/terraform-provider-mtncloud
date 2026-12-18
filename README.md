# Terraform Provider for MTN Cloud

Community Terraform provider for [MTN Cloud](https://console.cloud.mtn.ng).

> Unofficial community project. Not affiliated with MTN Nigeria.

## Status

This provider covers the highest-value MTN Cloud workflows:

- Discover groups, instance types, virtual images, networks, resource pools,
  security groups, and service plans (data sources).
- Provision compute instances using human-friendly names.
- Manage networks (create/update/delete) using human-friendly group/zone/type/pool names.
- Manage security groups and security group rules.
- Manage MTN routers with resource-pool, subnet, and external-network inputs.
- Manage S3-compatible storage buckets and archive buckets.

## AI coding assistants

The [MTN Cloud Terraform skill](skills/mtncloud-terraform/SKILL.md) helps
agents write and review HCL for `mahveotm/mtncloud`. It includes guidance on
project selection, VM recovery, budgets and storage, plus two example modules.
The [monitoring example](skills/mtncloud-terraform/assets/monitoring/main.tf)
works with v0.2.16. The [web VM example](skills/mtncloud-terraform/assets/web/main.tf)
requires a build with `mtncloud_networks`, `mtncloud_plans` and instance
`network_id`. These are absent from v0.2.16.

For [Codex](https://developers.openai.com/codex/skills/), run these commands
from this checkout to install the skill in a Terraform project. Replace the
example path with your project root.

```sh
project=/path/to/terraform-project
mkdir -p "$project/.agents/skills"
cp -R skills/mtncloud-terraform "$project/.agents/skills/"
```

For other agents that support skills, copy the entire `mtncloud-terraform`
directory into their skills location. Try this prompt in the target project.

> Use $mtncloud-terraform to review my VM configuration. Check the installed
> provider version, project, network and firewall rules. Flag any replacement
> risks. Do not apply changes.

## Example

Use a build with instance `network_id` support. Replace the example network ID
and administrator address before deploying. For SSH, `destination_port_range`
selects the server port. Leave `port_range` unset so the client can choose its
source port. Check the default security group for broader access too.
If you used the old example, [review the in-place source port change](docs/resources/security_group_rule.md#correcting-an-existing-rule).

```hcl
terraform {
  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = "~> 0.1"
    }
  }
}

provider "mtncloud" {
  # Set MTN_CLOUD_TOKEN in the environment.
  group         = "MTNNG_CLOUD_AZ_1"
  resource_pool = "my-project"
}

resource "mtncloud_security_group" "web" {
  name        = "web-servers"
  description = "SSH from one administrator address"
}

resource "mtncloud_security_group_rule" "ssh" {
  security_group_id      = mtncloud_security_group.web.id
  name                   = "allow-ssh"
  direction              = "ingress"
  policy                 = "accept"
  protocol               = "tcp"
  destination_port_range = "22"
  source_type            = "cidr"
  source                 = "203.0.113.10/32"
  destination_type       = "instance"
  ethertype              = "IPv4"
  enabled                = true
}

resource "mtncloud_instance" "web" {
  name       = "web-01"
  type       = "MTN-CS10"
  plan       = "G2S4"
  network_id = 123 # Replace with an active network ID in this project.

  security_group = mtncloud_security_group.web.name
  labels         = ["terraform", "web"]
}
```

## Authentication

Token authentication:

```hcl
provider "mtncloud" {
  token = var.mtncloud_token
}
```

Username/password authentication:

```hcl
provider "mtncloud" {
  username = var.mtncloud_username
  password = var.mtncloud_password
}
```

Supported environment variables:

- `MTN_CLOUD_URL`
- `MTN_CLOUD_TOKEN`
- `MTN_CLOUD_USERNAME`
- `MTN_CLOUD_PASSWORD`
- `MTN_CLOUD_TIMEOUT`
- `MTN_CLOUD_VERIFY_SSL`

### Troubleshooting HTTP 403

Use the method and endpoint in the diagnostic to identify the denied operation.
An API denial suggests checking the token scope, account role and project access.
A firewall block may include a support reference to share with MTN Cloud.
If the response is inconclusive, check proxy and IP access policies. A 403 alone
does not establish a geographic restriction. The provider omits query strings
and raw denial bodies from these diagnostics.

### Boolean responses

MTN may return a flag as a JSON boolean, a numeric 1 or 0, or a string such as
`"on"`, `"off"`, `"yes"`, `"no"`, `"true"`, `"false"`, `"1"` or `"0"`.
The provider accepts mixed case and surrounding whitespace in these strings.
An unrecognized value raises a decoding error. If MTN explicitly reports
failure, Terraform reports the refusal even when the HTTP status is 200.

## Local Development

```bash
make test
make build
make install-local
```

Then use the local development source address:

```hcl
terraform {
  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = "0.1.0"
    }
  }
}
```

## Router gateways

External router gateways can be discovered by name with
`mtncloud_external_network`, or listed with `mtncloud_external_networks`. See the
[router example](examples/resources/mtncloud_router/README.md) for the complete
workflow using existing networks.

## Import

```bash
terraform import mtncloud_instance.web 123
terraform import mtncloud_network.app 99
terraform import mtncloud_security_group.web 42
terraform import mtncloud_security_group_rule.ssh 42:99
terraform import mtncloud_storage_bucket.archive 7
terraform import mtncloud_archive_bucket.vault 12
```

## License

Licensed under the [Mozilla Public License 2.0](LICENSE).
