terraform {
  required_version = ">= 1.11"
  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = ">= 0.6.5, < 0.8.0"
    }
  }
}

variable "tenant_id" {
  type     = number
  nullable = false
}

variable "principal_ids" {
  type     = list(number)
  nullable = false
  validation {
    condition     = length(var.principal_ids) > 0
    error_message = "Supply a nonempty list of approved principal IDs."
  }
}

variable "project_ids" {
  type     = set(number)
  nullable = false
  validation {
    condition     = length(var.project_ids) > 0
    error_message = "Supply a nonempty list of approved project IDs."
  }
}

variable "policy_file" {
  type     = string
  nullable = false
}

variable "policy_sha256" {
  type     = string
  nullable = false
}

provider "mtncloud" {
  allowed_principal_ids   = var.principal_ids
  placement_policy_file   = var.policy_file
  placement_policy_sha256 = var.policy_sha256
  expected_tenant_id      = var.tenant_id
  insecure                = false
}

data "mtncloud_placement_review" "scope" {
  project_ids = var.project_ids
  lifecycle {
    postcondition {
      condition     = self.complete && length(self.exceptions) == 0
      error_message = "Resolve unverified placement or missing approval before deployment."
    }
  }
}

output "objects_reviewed" {
  value = length(data.mtncloud_placement_review.scope.observations)
}
