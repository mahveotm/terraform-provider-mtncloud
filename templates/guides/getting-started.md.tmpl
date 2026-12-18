---
page_title: "First plan and authentication"
description: "Discover MTN inventory without creating resources."
---

# First plan and authentication

Use the final HTTPS console URL. Save a short-lived bearer token in a file
readable only by your account. Set `MTN_CLOUD_TOKEN_FILE` to its absolute
path. Unset `MTN_CLOUD_TOKEN` and password credentials to avoid conflicts.
The provider rereads the file following a rejected token. Rotate the file
before the current credential expires. A static token cannot renew.

Save the following as `main.tf` in an empty directory.

```terraform
terraform {
  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = "~> 0.5.0"
    }
  }
}

provider "mtncloud" {}

data "mtncloud_groups" "visible" {}

output "sites" {
  value = data.mtncloud_groups.visible.groups
}
```

Run `terraform init`, `terraform validate` and `terraform plan`. The plan
should contain outputs and no managed resource changes. Check the tenant
and group IDs before choosing a project. For separate tenants use aliased
provider configurations and separate credentials. Keep state and saved
plans in access-controlled storage. Redaction in the CLI does not remove
sensitive values from state.
