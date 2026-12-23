---
page_title: "Tutorial - Import existing infrastructure"
description: "Adopt an existing VM, manage one setting and release it without deleting the VM."
---

# Import existing infrastructure

Bring a VM created in the console or catalog under partial Terraform
management. Start by importing its settings, change only the description,
then release the settings without deleting the VM.

## 1. Confirm ownership

Choose a test VM you can read and update. Record the tenant, project,
numeric VM ID, current description and power state from MTN Cloud. Check
that no other workspace manages this VM or its settings. Pause competing
edits. If it is already tracked elsewhere, coordinate a state transfer first.

The [settings resource](../resources/instance_settings.md) leaves the VM
intact on removal. Importing the full [instance](../resources/instance.md)
gives Terraform control over VM deletion and replacement.

Use Terraform 1.6 or later for the variable in the `import` block and
[configure a token file](getting-started.md).
From the repository root, copy the [adopt-vm-settings example](https://github.com/mahveotm/terraform-provider-mtncloud/tree/main/examples/adopt-vm-settings)
into a new, private directory. Keep this directory and its state until cleanup.

```sh
umask 077
lab="$HOME/mtn-labs/adopt-vm-settings"
mkdir -p "$HOME/mtn-labs"
mkdir "$lab" && cp examples/adopt-vm-settings/main.tf "$lab/" && cd "$lab"
```

Stop if the directory already exists.

The example uses Terraform's configuration-driven import. The same ID
selects the object to import and the VM whose settings Terraform manages.

```terraform
terraform {
  required_version = ">= 1.6"
  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = ">= 0.6.5, < 0.8.0"
    }
  }
}

provider "mtncloud" {}

variable "instance_id" {
  type        = string
  description = "Numeric ID of the existing VM in the authenticated tenant."
  nullable    = false
}

variable "description" {
  type        = string
  description = "Leave unset during import. Set only when ready to manage the description."
  default     = null
}

resource "mtncloud_instance_settings" "app" {
  instance_id = var.instance_id
  description = var.description
}

import {
  to = mtncloud_instance_settings.app
  id = var.instance_id
}
```

## 2. Import without changing the VM

Create `terraform.tfvars` with the verified ID. Leave `description` unset.

```hcl
instance_id = "123"
```

```sh
terraform init
terraform validate
terraform plan -out=adopt.plan
```

Expect **1 to import, 0 to add, 0 to change, 0 to destroy**. Stop on a
different result. Check the tenant, ID, current state and any automatically
loaded variable files. After verifying the import target, run the following.

```sh
terraform apply adopt.plan
terraform state show mtncloud_instance_settings.app
terraform plan
```

Confirm the ID and description against the console and expect no changes
on the second plan. Keep state and saved plans private.

## 3. Manage one setting

Append this line to `terraform.tfvars` using a description different from
the original.

```hcl
description = "Payments API test VM"
```

Run `terraform plan -out=description.plan`. Expect a single in-place
description update. If a restart, resize or replacement appears, stop
and inspect the configuration. Otherwise run `terraform apply description.plan`,
verify the description in MTN Cloud and run `terraform plan` again.

## 4. Keep or release management

To keep managing the description, retain the configuration and protected
state. To finish the exercise, restore the original description explicitly
and review and apply the change. Use `description = ""` to clear it if
originally empty. Omitting the field stops managing it and leaves its
current value in place.

Remove **both** the `import` block and the `mtncloud_instance_settings`
resource from `main.tf`. Keep the provider configuration. Run
`terraform plan -out=release.plan`. Expect one removal of
`mtncloud_instance_settings.app`. Stop if any full VM resource is listed.
Apply with `terraform apply release.plan`, then check that `terraform state list`
is empty and the original VM still has the same ID, description and power
state. Its usual charges continue.

## Resource-specific import notes

- For [Cypher secrets](../resources/cypher_secret.md), import the path
  below `secret/`. Import cannot recover the original value. Supplying even
  the same value can replace the secret on the first apply. Coordinate
  rotation with consumers before approving a replacement.
- Restore [credential](../resources/credential.md) inputs from the
  original secret manager. Importing a [key pair](../resources/key_pair.md)
  cannot recover its private key.
- For [catalog orders](support.md), import the inventory item
  ID. Reconcile the original inputs before applying. Import cannot authorize
  VM deletion.
- For [security group rules](../resources/security_group_rule.md),
  include both the group ID and the full rule ID. Importing a catalog rule
  can create an inventory record.
