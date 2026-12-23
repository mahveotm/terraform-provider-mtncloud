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

variable "network_id" { type = number }
variable "instance_type" { type = string }
variable "plan_name" { type = string }
variable "run_id" { type = string }

resource "mtncloud_instance" "test" {
  name          = "integration-${var.run_id}"
  type          = var.instance_type
  plan          = var.plan_name
  network_id    = var.network_id
  shutdown_days = 1
  expire_days   = 2
  labels        = ["integration", "temporary"]
}
