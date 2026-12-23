# Choose a month for which MTN has published a tenant invoice.
data "mtncloud_billing_summary" "monthly" {
  period = "202612"
}

output "reported_charges" {
  value = {
    amount   = data.mtncloud_billing_summary.monthly.total_price
    running  = data.mtncloud_billing_summary.monthly.running_price
    currency = data.mtncloud_billing_summary.monthly.currency
    estimate = data.mtncloud_billing_summary.monthly.estimate
  }
}
