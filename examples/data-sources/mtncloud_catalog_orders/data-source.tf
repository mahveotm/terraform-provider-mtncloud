# Omit execution_status to include items without workflow evidence.
data "mtncloud_catalog_orders" "completed" {
  execution_status = "success"
}

output "inventory_ids" {
  value = data.mtncloud_catalog_orders.completed.orders[*].id
}
