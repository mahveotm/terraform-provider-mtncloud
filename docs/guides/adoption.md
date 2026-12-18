---
page_title: "Import existing infrastructure"
description: "Import VM settings and review resource-specific import requirements."
---

# Import existing infrastructure

For a console or catalog VM, adopt selected settings first. Verify the
numeric ID under Instances and replace both occurrences of 123 below.
Terraform 1.5 or newer supports this configuration-driven import.

```terraform
resource "mtncloud_instance_settings" "app" {
  instance_id = "123"
}

import {
  to = mtncloud_instance_settings.app
  id = "123"
}
```

Run `terraform plan -out=adopt.plan`. Expect one import and no infrastructure
changes. Apply that saved plan only after verifying the identity. Run a
second plan. Add settings individually. Destroying this settings resource
leaves the VM intact. Importing the same VM as `mtncloud_instance` grants
full lifecycle management, including deletion.

## Resource-specific import notes

- For Cypher, import the relative path below `secret/`. The prior secret value cannot be recovered from state created by import. Even supplying the same required value can delete and recreate the secret on the first apply. Stop if the plan shows replacement and coordinate rotation first.
- Restore external credentials from the original secret manager. Key pairs cannot recover an existing private key through import.
- For catalog orders, import the inventory item ID. Reconcile the original inputs before applying. Import cannot authorize VM deletion.
- For security group rules, preserve the complete composite identifier. A numeric legacy rule and a cloud rule have different ownership records.
