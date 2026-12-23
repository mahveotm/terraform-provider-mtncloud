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

provider "mtncloud" {
  expected_tenant_id = var.tenant_id
  insecure           = false
}

variable "expected_user_ids" {
  type     = set(number)
  nullable = false
  validation {
    condition     = length(var.expected_user_ids) > 0
    error_message = "Supply a nonempty independent roster."
  }
}

variable "incompatible_role_pairs" {
  type     = set(object({ role_a = number, role_b = number }))
  nullable = false
  validation {
    condition     = length(var.incompatible_role_pairs) > 0
    error_message = "Select at least one prohibited combination of roles."
  }
}

variable "window" {
  type     = object({ start = string, end = string })
  nullable = false
}
variable "approved_event_ids" {
  type     = set(string)
  nullable = false
}

data "mtncloud_access_review" "roles" {
  tenant_id                     = var.tenant_id
  expected_user_ids             = var.expected_user_ids
  incompatible_role_pairs       = var.incompatible_role_pairs
  require_effective_permissions = true

  lifecycle {
    postcondition {
      condition     = self.complete && length(self.conflicts) == 0
      error_message = "Investigate missing access evidence or conflicting role assignments."
    }
  }
}

data "mtncloud_privileged_activity" "window" {
  tenant_id          = var.tenant_id
  start              = var.window.start
  end                = var.window.end
  approved_event_ids = var.approved_event_ids

  lifecycle {
    postcondition {
      condition     = self.complete && length(self.unapproved_event_ids) == 0 && length(self.missing_event_ids) == 0
      error_message = "Reconcile missing and unapproved events with the external review."
    }
  }
}

output "approved_event_count" {
  value = length(var.approved_event_ids)
}
