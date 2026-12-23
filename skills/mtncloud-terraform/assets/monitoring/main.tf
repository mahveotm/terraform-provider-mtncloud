terraform {
  required_version = ">= 1.5"
  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = ">= 0.6.5, < 0.8.0"
    }
  }
}

variable "name" { type = string }
variable "url" { type = string }
variable "oncall_email" { type = string }

resource "mtncloud_contact" "oncall" {
  name          = "${var.name}-oncall"
  email_address = var.oncall_email
}

resource "mtncloud_monitoring_check" "web" {
  name           = var.name
  check_type     = "webGetCheck"
  severity       = "critical"
  check_interval = 120000
  config         = jsonencode({ webUrl = var.url })
}

resource "mtncloud_monitoring_alert" "web" {
  name         = "${var.name}-critical"
  min_severity = "critical"
  check_ids    = [tonumber(mtncloud_monitoring_check.web.id)]
  contact_ids  = [tonumber(mtncloud_contact.oncall.id)]
}
