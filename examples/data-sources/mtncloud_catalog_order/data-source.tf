variable "inventory_id" {
  type = number
}

data "mtncloud_catalog_order" "existing" {
  id = var.inventory_id
}

output "workflow_status" {
  value = data.mtncloud_catalog_order.existing.execution_status
}
