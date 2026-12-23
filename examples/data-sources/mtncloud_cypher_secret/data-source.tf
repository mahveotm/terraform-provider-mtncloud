data "mtncloud_cypher_secret" "db_password" {
  key = "myapp/db-password"
}

# Terraform stores data.mtncloud_cypher_secret.db_password.value in state.
