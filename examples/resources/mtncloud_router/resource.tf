terraform {
  required_version = ">= 1.5"
  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = ">= 0.6.5, < 0.8.0"
    }
  }
}

variable "group" {
  type    = string
  default = "MTNNG_CLOUD_AZ_1"
}

variable "resource_pool" {
  type        = string
  description = "Existing resource pool name or code."
}

variable "internal_network_name" {
  type        = string
  description = "Existing internal network in the selected resource pool. All its subnets will be attached."
}

variable "external_network_name" {
  type    = string
  default = "public-network-01"
}

variable "router_name" {
  type    = string
  default = "app-router"
}

variable "cloud_id" {
  type        = number
  default     = null
  description = "Select a cloud if the project name or code is ambiguous."
}

# Configure MTN_CLOUD_TOKEN_FILE on the runner.
provider "mtncloud" {
  group         = var.group
  resource_pool = var.resource_pool
  cloud_id      = var.cloud_id
}

data "mtncloud_projects" "visible" {}

locals {
  matches = [for p in data.mtncloud_projects.visible.projects : p
    if p.name == var.resource_pool || p.code == var.resource_pool
  ]
  project = one(local.matches)
}

data "mtncloud_external_network" "public" {
  name     = var.external_network_name
  cloud_id = local.project.cloud_id
}

data "mtncloud_network" "internal" {
  name             = var.internal_network_name
  cloud_id         = local.project.cloud_id
  resource_pool_id = local.project.id
}

resource "mtncloud_router" "app" {
  name     = var.router_name
  cloud_id = local.project.cloud_id

  external_network_id = tonumber(data.mtncloud_external_network.public.id)
  internal_subnet_ids = data.mtncloud_network.internal.subnet_ids
}

output "router_id" {
  value = mtncloud_router.app.id
}

output "router_external_ip" {
  value = mtncloud_router.app.external_ip
}
