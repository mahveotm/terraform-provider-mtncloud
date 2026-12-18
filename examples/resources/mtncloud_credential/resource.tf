# Terraform 1.11+. Publish the next Cypher key before increasing the version.
ephemeral "mtncloud_cypher_secret" "registry" {
  key = "payments/registry/v7"
}

resource "mtncloud_credential" "registry" {
  name                = "payments-registry"
  type                = "username-password"
  username            = "svc-payments"
  password_wo         = ephemeral.mtncloud_cypher_secret.registry.value
  password_wo_version = 7
}

# Legacy arguments are sensitive but retained in state.
resource "mtncloud_credential" "object_store" {
  type       = "access-key-secret"
  name       = "s3-backups"
  access_key = var.s3_access_key
  secret_key = var.s3_secret_key
}
