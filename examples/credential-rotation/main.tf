terraform {
  required_version = ">= 1.11"
  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = ">= 0.6.3, < 1.0.0"
    }
  }
}

variable "tenant_id" {
  type        = number
  nullable    = false
  description = "Expected MTN tenant ID, verified before reading the secret."
  validation {
    condition     = var.tenant_id > 0 && floor(var.tenant_id) == var.tenant_id
    error_message = "Choose a positive integer tenant ID."
  }
}

provider "mtncloud" {
  expected_tenant_id = var.tenant_id
  insecure           = false
}

variable "rotation_name" {
  type        = string
  nullable    = false
  description = "Unique name for this disposable credential and its Cypher directory."
  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{2,39}$", var.rotation_name))
    error_message = "Use 3 to 40 lowercase letters, digits or hyphens, starting with a letter."
  }
}

variable "password_version" {
  type        = number
  nullable    = false
  description = "Select the matching prepublished Cypher value and trigger a credential update."
  validation {
    condition     = var.password_version >= 1 && floor(var.password_version) == var.password_version
    error_message = "Specify a positive integer password version."
  }
}

ephemeral "mtncloud_cypher_secret" "password" {
  key = "${var.rotation_name}/v${var.password_version}"
}

resource "mtncloud_credential" "example" {
  name                = var.rotation_name
  type                = "username-password"
  username            = "rotation-example"
  enabled             = false
  password_wo         = ephemeral.mtncloud_cypher_secret.password.value
  password_wo_version = var.password_version
}

output "credential_id" {
  value = mtncloud_credential.example.id
}
