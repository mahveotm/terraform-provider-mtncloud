terraform {
  required_version = ">= 1.11.0"
}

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
