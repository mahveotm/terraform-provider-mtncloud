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

locals {
  networks = {
    services = "10.57.10.0/24"
    build    = "10.57.20.0/24"
    test     = "10.57.30.0/24"
  }
}

data "mtncloud_networks" "project" {}

resource "mtncloud_network" "site" {
  for_each = local.networks

  name             = "demo-${each.key}-net"
  type             = "openstackPrivate"
  cidr             = each.value
  gateway          = cidrhost(each.value, 1)
  dhcp_server      = true
  assign_public_ip = false
  active           = true

  lifecycle {
    precondition {
      condition     = alltrue([for n in data.mtncloud_networks.project.networks : n.cidr != each.value || n.name == "demo-${each.key}-net"])
      error_message = "Another network in the project already uses this CIDR."
    }
  }
}

data "mtncloud_network" "site" {
  for_each         = mtncloud_network.site
  name             = each.value.name
  cloud_id         = each.value.cloud_id
  resource_pool_id = each.value.resource_pool_id
}

resource "mtncloud_router" "site" {
  for_each = data.mtncloud_network.site

  name                = "demo-${each.key}-router"
  cloud_id            = each.value.cloud_id
  internal_subnet_ids = each.value.subnet_ids

  lifecycle {
    precondition {
      condition     = each.value.id == mtncloud_network.site[each.key].id && length(each.value.subnet_ids) == 1
      error_message = "Expected the newly created network with one internal subnet."
    }
  }
}

resource "mtncloud_network_peering" "services" {
  name          = "demo-services"
  design        = "hub_and_spoke"
  hub_router_id = tonumber(mtncloud_router.site["services"].id)
  router_ids    = [for router in mtncloud_router.site : tonumber(router.id)]
}

output "network_ids" {
  value = { for site, net in mtncloud_network.site : site => tonumber(net.id) }
}

output "router_ids" {
  value = { for site, router in mtncloud_router.site : site => tonumber(router.id) }
}
