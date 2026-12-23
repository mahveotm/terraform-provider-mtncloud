# Select only consolidated tenant invoices across all visible months.
data "mtncloud_invoices" "monthly" {
  ref_type        = "Account"
  summary_invoice = true
}
