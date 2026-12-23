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

output "drill_minutes" {
  value = {
    data_loss     = data.mtncloud_recovery_readiness.vm.observed_rpo_minutes
    recovery_time = data.mtncloud_recovery_readiness.vm.observed_rto_minutes
  }
}
