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
      condition     = self.complete && length(self.violations) == 0
      error_message = "VM exposure or unresolved network evidence blocks promotion."
    }
  }
}

variable "evidence" {
  type = object({
    backup_id   = number
    review_id   = string
    public_key  = string
    backup_file = string
    drill_file  = string
  })
  nullable = false
}

variable "objectives" {
  type = object({
    max_rpo_minutes    = number
    max_rto_minutes    = number
    max_drill_age_days = number
  })
  nullable = false
}

data "mtncloud_recovery_readiness" "vm" {
  instance_id         = var.instance_id
  backup_id           = var.evidence.backup_id
  max_rpo_minutes     = var.objectives.max_rpo_minutes
  max_rto_minutes     = var.objectives.max_rto_minutes
  max_drill_age_days  = var.objectives.max_drill_age_days
  review_id           = var.evidence.review_id
  evidence_public_key = var.evidence.public_key
  backup_record_file  = var.evidence.backup_file
  drill_record_file   = var.evidence.drill_file

  lifecycle {
    postcondition {
      condition     = self.ready
      error_message = "Recovery evidence is incomplete or exceeds the approved objectives."
    }
  }
}

output "ready" {
  value = data.mtncloud_recovery_readiness.vm.ready && data.mtncloud_instance_exposure.vm.complete && length(data.mtncloud_instance_exposure.vm.violations) == 0
}
