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

data "mtncloud_networks" "project" {}
data "mtncloud_instances" "project" {}

output "networks" {
  value = [for n in data.mtncloud_networks.project.networks : {
    id = n.id, name = n.name, status = n.status
  }]
}

output "instances" {
  value = [for vm in data.mtncloud_instances.project.instances : {
    id                 = vm.id
    name               = vm.name
    networks           = vm.network_ids
    public_ip_reported = try(trimspace(vm.public_ip) != "", false)
  }]
}
