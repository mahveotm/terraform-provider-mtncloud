# Check pricing and spending limits

Use the same console, identity, project and plan as Terraform. Check costs at plan review and again before apply if the target, price, usage or billing period changes. A successful plan cannot guarantee approval by MTN Cloud.

## Read-only checks

1. Confirm the effective MTN Cloud price policies, scope, currency and billing period with the account administrator. If access is restricted, report the gap. An empty list cannot establish unrestricted spending.
2. Obtain a current quote for the exact configuration, including disks, networking, quantities and any overlap during replacement. For a VM, use `mtncloud_plans` to identify the project plan and capacity. The lookup cannot quote a price.
3. Confirm the remaining allowance under each applicable policy. Compare charges, reservations and usage only when their scopes, units, currencies and periods match. A budget records a target. An invoice reports charges that may lag usage. Neither establishes remaining credit.

Check the installed provider schema for these optional controls.

- `require_verified_catalog_price = true` blocks new `*_order` purchases while the provider cannot verify catalog prices. It leaves receipt reads and other resource types available.
- If the provider supports `monthly_spending_limit`, review the tenant, currency, threshold and covered resources for each alias. It checks reported account charges before covered creates. It cannot price a new request, reserve funds or limit in-place updates.
- If available, `mtncloud_billing_summary` reports the tenant's monthly invoice. Check `total_price`, `currency`, `estimate` and `last_cost_date` together. Never add the running price, resource invoices or overlapping views to the account total.

## Report with the plan

Show the target, added charge, available amount, currency, period, evidence and any missing inputs. Use one of these outcomes.

- **Within observed limits** when coverage is complete and the full incremental charge fits every applicable limit. Admission can still change.
- **Blocked** when any applicable limit would be exceeded or an earlier rejection for this deployment remains unresolved. Stop before apply. Report the shortfall and seek a revised configuration or confirmation of a policy change. Do not change budgets or policies to bypass a limit.
- **Unverified** when access, scope, price or allowance is incomplete. Explain the gap before deployment and request the missing quote or allowance from the account administrator. If the user requires a confirmed spending ceiling, wait for verification. Otherwise disclose the risk of partial creation and proceed only within the user’s authorization.

For example, a 403 on policies and prices with readable budgets and historical usage leaves affordability unverified. If the same configuration already failed a price check, keep it blocked pending resolution.
