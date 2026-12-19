---
page_title: "First plan and authentication"
description: "Connect to MTN Cloud and list visible groups without creating infrastructure."
---

# First plan and authentication

## Choose one sign-in method

Use the final HTTPS console URL for your tenant. Set `MTN_CLOUD_URL` if
you use a different console from `https://console.cloud.mtn.ng`. Keep
certificate verification enabled. Clear credentials for other methods
from the environment and provider configuration.

| Method | Environment variables | When a request returns HTTP 401 |
|---|---|---|
| Token file | `MTN_CLOUD_TOKEN_FILE` | The provider rereads the file and retries once if the token changed. |
| Static token | `MTN_CLOUD_TOKEN` | Supply a new token and rerun the command. |
| Password | `MTN_CLOUD_USERNAME` and `MTN_CLOUD_PASSWORD` | The provider signs in again. |

For a token file, save one short-lived bearer token outside the repository.
Restrict read access to your account and replace the file atomically before
expiry. For separate tenants, use aliased providers and separate credentials.

## List visible groups

Save this as `main.tf` in an empty directory. The example uses a token file
and selects the v0.6 release line starting at v0.6.4.

```terraform
terraform {
  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = "~> 0.6.4"
    }
  }
}

provider "mtncloud" {}

data "mtncloud_groups" "visible" {}

output "groups_by_id" {
  value = { for group in data.mtncloud_groups.visible.groups : group.id => group.name }
}
```

Replace the path and run the following commands from that directory.

```sh
unset MTN_CLOUD_TOKEN MTN_CLOUD_USERNAME MTN_CLOUD_PASSWORD
export MTN_CLOUD_TOKEN_FILE=/absolute/path/to/mtn-token
terraform init
terraform validate
terraform plan
```

## Check the result

Look for `groups_by_id` under **Changes to Outputs**. Match the group IDs
and names to your tenant in MTN Cloud. This plan should propose no managed
resource changes. You can stop without running `terraform apply`.

- **Empty result** — Confirm that the account can list groups in the intended tenant.
- **HTTP 401** — Check the token expiry, file path and permissions.
- **HTTP 403** — Check the [denied request](recovery.md#troubleshooting-http-403) before retrying.

Keep state and saved plans in access-controlled storage. CLI redaction
does not remove sensitive values from state. To manage an existing VM,
start with [importing selected settings](adoption.md).
