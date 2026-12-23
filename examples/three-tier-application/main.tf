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

locals {
  tiers = {
    web = { cidr = "10.42.10.0/24", from = "web", port = "443" }
    app = { cidr = "10.42.20.0/24", from = "web", port = "8443" }
    db  = { cidr = "10.42.30.0/24", from = "app", port = "5432" }
  }
}

resource "mtncloud_network" "tier" {
  for_each = local.tiers

  name             = "demo-${each.key}-net"
  type             = "openstackPrivate"
  cidr             = each.value.cidr
  gateway          = cidrhost(each.value.cidr, 1)
  dhcp_server      = true
  assign_public_ip = false
  active           = true
}

# Routers attach subnet IDs, while VMs attach network IDs.
data "mtncloud_network" "tier" {
  for_each = mtncloud_network.tier

  name             = each.value.name
  cloud_id         = each.value.cloud_id
  resource_pool_id = each.value.resource_pool_id

  lifecycle {
    postcondition {
      condition     = self.id == each.value.id && length(self.subnet_ids) == 1
      error_message = "Expected the new network with exactly one subnet."
    }
  }
}

resource "mtncloud_router" "internal" {
  name                = "demo-internal"
  cloud_id            = mtncloud_network.tier["web"].cloud_id
  internal_subnet_ids = [for n in data.mtncloud_network.tier : one(n.subnet_ids)]
}

resource "mtncloud_security_group" "tier" {
  for_each = local.tiers
  name     = "demo-${each.key}"
  active   = true
}

resource "mtncloud_security_group_rule" "service" {
  for_each = local.tiers

  security_group_id      = mtncloud_security_group.tier[each.key].id
  name                   = "${each.value.from}-to-${each.key}"
  direction              = "ingress"
  policy                 = "accept"
  protocol               = "tcp"
  destination_port_range = each.value.port
  source_type            = "cidr"
  source                 = local.tiers[each.value.from].cidr
  destination_type       = "instance"
  ethertype              = "IPv4"
  enabled                = true
}

resource "mtncloud_instance" "tier" {
  for_each = local.tiers

  name           = "demo-${each.key}-01"
  type           = var.instance_type
  plan           = var.plan_name
  network_id     = tonumber(mtncloud_network.tier[each.key].id)
  security_group = mtncloud_security_group.tier[each.key].name
  install_agent  = false

  depends_on = [mtncloud_router.internal, mtncloud_security_group_rule.service]
}

output "tier_addresses" {
  value = { for tier, vm in mtncloud_instance.tier : tier => vm.primary_ip }
}
