# Terraform retains the managed value in state. Protect state and saved plans.
variable "db_password" {
  type      = string
  sensitive = true
}

resource "mtncloud_cypher_secret" "db_password" {
  key   = "myapp/db-password"
  value = var.db_password
  ttl   = 0 # 0 = no expiry
}
