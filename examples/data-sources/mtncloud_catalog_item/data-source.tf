# Choose exactly one of code, name or id.
data "mtncloud_catalog_item" "mysql" {
  code = "MySQLINST01"
}

output "mysql_inputs" {
  value = data.mtncloud_catalog_item.mysql.inputs
}
