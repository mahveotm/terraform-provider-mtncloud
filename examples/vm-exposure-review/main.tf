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

variable "instance_id" {
  type     = number
  nullable = false
}

variable "audit_only" {
  type     = bool
  default  = false
  nullable = false
}

variable "project_id" {
  type     = number
  nullable = false
}

variable "permitted_ingress" {
  type    = set(object({ protocol = string, ports = optional(string), cidr = string }))
  default = []
}

variable "permitted_egress" {
  type    = set(object({ protocol = string, ports = optional(string), cidr = string }))
  default = []
}

data "mtncloud_instance_exposure" "vm" {
  instance_id       = var.instance_id
  project_id        = var.project_id
  forbid_public_ip  = true
  permitted_ingress = var.permitted_ingress
  permitted_egress  = var.permitted_egress

  lifecycle {
    postcondition {
      condition     = var.audit_only || (self.complete && length(self.violations) == 0)
      error_message = "Review unresolved evidence and unexpected exposure before promotion."
    }
  }
}

output "exposure" {
  value = {
    complete           = data.mtncloud_instance_exposure.vm.complete
    violation_count    = length(data.mtncloud_instance_exposure.vm.violations)
    unresolved_count   = length(data.mtncloud_instance_exposure.vm.unresolved)
    unexpected_permits = length(data.mtncloud_instance_exposure.vm.unexpected_permits)
  }
}
