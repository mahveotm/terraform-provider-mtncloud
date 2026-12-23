---
name: mtncloud-terraform
description: Write, review, import or troubleshoot Terraform configurations using mahveotm/mtncloud for MTN Cloud. Covers placement, catalog lookups, access, pricing, storage, monitoring and recovery. Use for HCL projects only.
---

# MTN Cloud Terraform

## Establish the target

- Verify `mahveotm/mtncloud` in the module's provider requirements and lock file. Check aliases and the target workspace. Preserve the project's source and constraints.
- For a new root module, declare `source = "mahveotm/mtncloud"` under `terraform.required_providers.mtncloud`. Select a release supporting the requested features. Use [Registry docs](https://registry.terraform.io/providers/mahveotm/mtncloud/latest/docs) with the version selector matching the project.
- Use one authentication method. Prefer `MTN_CLOUD_TOKEN_FILE` pointing to a protected token file. Alternatives are `MTN_CLOUD_TOKEN` or both `MTN_CLOUD_USERNAME` and `MTN_CLOUD_PASSWORD`. Keep credentials out of prompts, examples and logs. Verify the HTTPS console and tenant before sending credentials.
- Resolve `group` (site) and `project` (alias for `resource_pool`) from the provider configuration or `MTN_CLOUD_GROUP` and `MTN_CLOUD_RESOURCE_POOL`. Set only one project argument. Check resource overrides. Use variables for unknown inputs when drafting. Resolve ambiguous targets before operating on them.

## Check capabilities

In an initialized root, inspect the installed provider. For example, list the available types and VM inputs with jq.

```sh
terraform providers schema -json | jq '
  .provider_schemas["registry.terraform.io/mahveotm/mtncloud"]
  | {resources: (.resource_schemas | keys),
     lookups: (.data_source_schemas | keys),
     vm: (.resource_schemas.mtncloud_instance.block.attributes | keys)}'
```

Check each attribute's type and whether it is required, optional or computed. Use the matching documentation and a plan to assess lifecycle behavior. A development override can differ from the locked release. Identify any override in the review and flag missing capabilities before proposing an upgrade. Preserve placement constraints.

## Choose the relevant workflow

- [Compute and networking](references/compute.md) covers nullable plan fields, dynamic sizing, plan changes and checking effective firewall access. Read it for VM requests. For ingress, verify the service port in `destination_port_range`. [Web VM template](assets/web/main.tf) requires project-scoped discovery and VM network selection. Check those capabilities first.
- [Operations](references/operations.md) covers budgets, monitoring, storage and related resource choices. [Monitoring template](assets/monitoring/main.tf) connects a single HTTP check to a contact.
- [Import and recovery](references/recovery.md) covers partial creation, unexpected replacement and missing read-back fields. Read before retrying a failed mutation.

Templates are separate root modules. Adapt the relevant blocks to existing provider wiring and version constraints.

## Look up catalog products and orders

- List visible products with `data "mtncloud_catalog_items"`. Set exactly one of `code`, `id` or `name` on `mtncloud_catalog_item` and inspect its `inputs`. Prefer a code across renames. If codes are hidden, use an ID or unique exact name.
- For a select or radio field, set `field` and one of `item_code`, `item_id` or `item_name` on `mtncloud_catalog_options`. Check group, project and dependencies if the result is empty. Only pass non-secret select, radio or checkbox values in `form_values`. They appear in URLs and Terraform state.
- Use `mtncloud_catalog_orders` to find an existing order, then pass its inventory ID to `mtncloud_catalog_order` as `id`. The `item_id` output identifies the product. A null `execution_status` means the outcome is unknown.
- These five data sources are read-only. Product-specific `*_order` resources submit purchases and track receipts. Check `provisioning_status` and verify delivery independently. Forgetting a receipt leaves any infrastructure billable.
- The `mtncloud_network_peering` resource submits its own workflow orders. Follow [peering recovery](references/recovery.md#an-uncertain-peering-order) if an order fails or times out.

## Verify changes

Run `terraform fmt -check` and `terraform validate` where available. For a fresh offline-backend validation directory, use `terraform init -backend=false` first (provider installation may need network access). Validation cannot confirm tenant availability or prices.

Before proposing or applying a billable create, replacement or resize, follow the [pricing and allowance check](references/pricing.md). Include the result in the plan review. For offline drafts mark it unverified.

For an authorized live plan, use the intended initialized backend and workspace. Review additions, replacements, deletions, public exposure and ongoing charges. Keep plans and state private. Report what was verified and what still depends on the tenant. A request to draft or plan ends before apply. Only mutate infrastructure or state within explicit authorization for the target and changes. After applying, check the resulting plan for unexpected drift.
