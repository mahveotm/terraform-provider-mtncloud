---
page_title: "Billing and spending controls"
description: "Read monthly MTN invoice amounts and block covered creates when reported charges reach a threshold."
---

# Billing and spending controls

**Availability.** Invoice data sources and `monthly_spending_limit` are
planned for v0.7.0. They are unavailable in v0.6.5. Check the selected
provider version in `.terraform.lock.hcl` before using these examples.
Follow the [upgrade guide](upgrading.md) when a compatible release is available.

Use a credential with identity and invoice read access over verified HTTPS.
Protect state and saved plans because they can contain invoice amounts and IDs.
The [budget resource](../resources/budget.md) records spending targets
separately. Creating a budget does not enable this provider check.

## Read one month's charges

Choose a month with an account invoice and set `period` to its year and
two-digit month (`YYYYMM`).

```terraform
data "mtncloud_billing_summary" "month" {
  period = "202612"
}

output "reported_charges" {
  value = {
    amount   = data.mtncloud_billing_summary.month.total_price
    running  = data.mtncloud_billing_summary.month.running_price
    currency = data.mtncloud_billing_summary.month.currency
    estimate = data.mtncloud_billing_summary.month.estimate
    as_of    = data.mtncloud_billing_summary.month.last_cost_date
  }
}
```

- [`mtncloud_billing_summary`](../data-sources/billing_summary.md) selects exactly one consolidated Account
  invoice for the authenticated tenant. Missing or ambiguous months fail.
- [`mtncloud_invoices`](../data-sources/invoices.md) lists the visible invoice history. Filter by `period`,
  exact `ref_type` or `summary_invoice`. Other levels also have summaries.
- [`mtncloud_resource_costs`](../data-sources/resource_costs.md) requires one period and one view. Choose
  `Instance` or `ComputeServer`. The same usage can appear in both and
  in the account invoice. Adding these views double counts charges.
  `resource_id` matches the selected view's reference ID. `project_id`
  matches explicit invoice attribution only. Check `unattributed_count`
  before interpreting an empty project result.

Each lookup reads and validates the visible invoice inventory before
filtering. An incomplete or invalid invoice in another period can block
the read. Prices preserve the original decimal as a string. Use `tonumber()` for
numeric comparisons within one currency. Review the estimate flag and
cost timestamp before relying on any amount. The API can report provisional
charges. It cannot establish wallet credit, an outstanding balance or the
amount remaining under MTN's price policy.

All three data sources expose MTN's `totalPrice` as `total_price` and
`runningPrice` as `running_price`. A missing running price returns `null`.
These amounts describe the same invoice. Do not add them together or
use one as a fallback for the other.

The values can differ substantially even after VM deletion. In a live
check, the server line items summed to `running_price`, but the last
item ended hours before the VM was deleted. Wait for the finalized invoice
before attributing a charge to a short test run.

## Block new provisioning at a threshold

Replace the tenant ID and limit with approved values. Add the settings to
each provider configuration that provisions infrastructure, including aliases.
Omit `monthly_spending_limit`
to disable this check. A configured limit requires `expected_tenant_id`
or a tenant-bound placement policy.

```terraform
provider "mtncloud" {
  expected_tenant_id = 123
  monthly_spending_limit = {
    currency = "NGN"
    amount   = "50000.00"
  }
}
```

Terraform checks the current UTC month's account `total_price` when planning
a new resource and again before creation, including saved plans. A reported
amount equal to or above the threshold blocks creation. Zero blocks every
covered create. Estimates count. Missing, ambiguous, negative or unreadable
totals, a currency mismatch, or a missing, future, previous-month or more
than 24-hour-old cost timestamp also block creation. This may temporarily
prevent provisioning after a month rolls over or when billing is idle.

The check covers creation of instances, catalog orders, volumes, snapshots,
backup jobs, networks, routers, network peerings, security groups, load
balancers, load balancer floating IPs, storage registrations, archive
buckets, MOS buckets and MOS objects. Reads, imports, in-place updates,
actions and deletions remain available. A replacement must pass the create
check even if Terraform destroys the previous object first. If the invoice
changes between planning and creation, the old object can be gone when
the check blocks its replacement. Review the replacement order before
applying a saved plan. Use `prevent_destroy` to block replacement of
critical resources. Where capacity and naming allow both objects to coexist,
`create_before_destroy` keeps the original until creation succeeds.

This control compares already reported charges. It cannot price the next
request, reserve funds across parallel applies, stop existing consumption
or enforce a hard budget. In-place changes such as scaling a VM can add
costs. Use MTN account policies for independent enforcement. To also
block unpriced catalog orders, see [catalog spending controls](https://registry.terraform.io/providers/mahveotm/mtncloud/latest/docs#catalog-spending-controls).

## Check replacement order before applying a saved plan

Terraform sends the old object's deletion separately from creation. The
provider cannot reliably distinguish that deletion from ordinary teardown.
For a release pipeline, run the optional Python 3 checker from the provider
repository in the initialized Terraform directory. Set `PROVIDER_REPO` to
the absolute path of your repository checkout. Pass the same protected
plan artifact to both commands. Use this only after reviewing and approving
the plan.

```sh
python3 "$PROVIDER_REPO/scripts/check_replacements.py" approved.tfplan &&
  terraform apply approved.tfplan
```

The checker reads `terraform show -json` without writing a JSON file. It
returns 1 for a destroy-first replacement of a managed resource from
`mahveotm/mtncloud`, 2 if it cannot verify the plan, and 0 otherwise.
It checks replacement order regardless of the configured limit. A direct
apply bypasses the checker. Separate deletion and creation at different
addresses are outside its scope. It permits standalone deletions, so
review those independently. Only use create-before-destroy when the two
objects can safely coexist.
