# Check pricing and spending limits

Use the same console, identity, project and plan as Terraform. Check at plan review and refresh before apply if the target, price, usage or billing period may have changed. A successful plan does not check admission.

## Read-only checks

Prefer an existing authenticated client or supported provider lookup. With authorized API access, use GET on the verified console. Keep bearer tokens out of command arguments and logs. Limit output to relevant fields. Do not create a resource to test admission.

1. **Policy.** Read `/api/policies?max=100&offset=0`. Follow `meta.total` by advancing the offset by the returned page size. If a page is empty or repeats before reaching the total, mark coverage incomplete and stop paging. Check enabled price limits, their configuration, currency, period and scope, including inherited tenant, site, cloud, project, role and per-user rules. A partial or empty list cannot establish unrestricted spending. On 403, report restricted visibility. If necessary, inspect only the relevant `permissions` entries from `/api/whoami` (such as `admin-policies`, `admin-global-policies` and `billing`). Never dump the user record.
2. **Price.** Get a current quote for the exact configuration from the tenant console or a supported pricing API. For a VM, match the selected project plan ID from `/api/instances/service-plans` using `zoneId`, `siteId`, `layoutId` and `resourcePoolId`. This may return capacity only. Where accessible, inspect `/api/service-plans/{id}` and related rates in `/api/prices`. Require a verified rate mapping, quantities, disk and other billable options. Include temporary overlap for replacements.
3. **Available amount.** Look for an explicit remaining allowance for each applicable policy in its details or the tenant console. Otherwise subtract usage and reservations only when the policy defines that calculation and all inputs cover the same scope, period, units and currency. `/api/usage` can show historical prices for visible resources. `/api/budgets` can show configured targets. Neither alone establishes remaining purchasing power. Never infer it from a proposed Terraform budget or an earlier rejection amount.

## Report with the plan

Show the target, added charge, available amount, currency, period, evidence and any missing inputs. Use one of these outcomes.

- **Within observed limits** when coverage is complete and the full incremental charge fits every applicable limit. Admission can still change.
- **Blocked** when any applicable limit would be exceeded or an earlier rejection for this deployment remains unresolved. Stop before apply. Report the shortfall and seek a revised configuration or confirmation of a policy change. Do not change budgets or policies to bypass a limit.
- **Unverified** when access, scope, price or allowance is incomplete. Explain the gap before deployment and request the missing quote or allowance from the account administrator. If the user requires a confirmed spending ceiling, wait for verification. Otherwise disclose the risk of partial creation and proceed only within the user’s authorization.

For example, a 403 on policies and prices with readable budgets and historical usage leaves affordability unverified. If the same configuration already failed a price check, keep it blocked pending resolution.
