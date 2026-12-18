data "mtncloud_catalog_items" "databases" {
  type       = "workflow"
  name_regex = "(?i)mysql|postgresql|database"
}

output "database_products" {
  value = { for product in data.mtncloud_catalog_items.databases.items : product.id => product.name }
}
