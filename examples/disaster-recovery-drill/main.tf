terraform {
  required_version = ">= 1.5"
  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = ">= 0.6.5, < 0.8.0"
    }
  }
}

variable "group" { type = string }
variable "project" { type = string }

provider "mtncloud" {
  group         = var.group
  resource_pool = var.project
  insecure      = false
}

variable "instance_type" { type = string }
variable "plan_name" { type = string }

variable "drill_active" {
  type        = bool
  default     = false
  description = "Start the recovery VM for the exercise. Set false to stop it afterwards."
}

data "mtncloud_plans" "recovery" {
  type = var.instance_type
}

resource "mtncloud_network" "recovery" {
  name             = "drill-recovery-net"
  type             = "openstackPrivate"
  cidr             = "10.56.10.0/24"
  gateway          = "10.56.10.1"
  dhcp_server      = true
  assign_public_ip = false
  active           = true
}

resource "mtncloud_instance" "recovery" {
  name           = "drill-recovery-01"
  type           = var.instance_type
  plan           = var.plan_name
  network_id     = tonumber(mtncloud_network.recovery.id)
  install_agent  = false
  wait_for_ready = true
  power_state    = var.drill_active ? "running" : "stopped"
  labels         = ["recovery-drill"]

  lifecycle {
    precondition {
      condition     = contains(data.mtncloud_plans.recovery.plans[*].name, var.plan_name)
      error_message = "Select an available plan name for this instance type in the recovery project."
    }
    postcondition {
      condition     = self.external_ip == null || self.external_ip == ""
      error_message = "Unexpected external IP. Isolate the VM and check its network before restoring data."
    }
  }
}

output "recovery_status" {
  value = mtncloud_instance.recovery.status
}
