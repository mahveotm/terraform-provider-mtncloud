# Pick one billing view. The same VM can also have ComputeServer charges.
data "mtncloud_resource_costs" "instances" {
  period   = "202612"
  ref_type = "Instance"

  # Optional filters use IDs reported on the invoices themselves.
  # resource_id = 123
  # project_id  = 456
}

output "invoices_without_project" {
  value = data.mtncloud_resource_costs.instances.unattributed_count
}
