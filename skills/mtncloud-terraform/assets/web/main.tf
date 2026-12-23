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
variable "network_name" { type = string }
variable "instance_type" { type = string }
# Set either a fixed plan name or minimum capacity for dynamic selection.
variable "plan_name" {
  type    = string
  default = null
}
variable "minimum" {
  type    = object({ vcpus = number, memory_gib = number })
  default = null
}
variable "name" { type = string }
variable "https_source_ipv4_cidr" { type = string }

provider "mtncloud" {
  group         = var.group
  resource_pool = var.project
}

data "mtncloud_networks" "project" {}

data "mtncloud_plans" "compatible" {
  type = var.instance_type
}

locals {
  networks = [for n in data.mtncloud_networks.project.networks : n if n.name == var.network_name]
  plans    = data.mtncloud_plans.compatible.plans
  gib      = 1073741824

  # Fixed-width keys sort numerically by CPU, RAM, disk and finally project plan ID.
  ranked = {
    for p in local.plans :
    format("%020d-%020d-%020d-%020d", p.max_cpu, p.max_memory, p.max_storage, p.id) => p.name
    if try(
      p.max_cpu >= var.minimum.vcpus && p.max_memory >= var.minimum.memory_gib * local.gib &&
      p.max_storage > 0 && p.max_storage % local.gib == 0,
      false
    )
  }
  selected = var.plan_name != null ? var.plan_name : try(values(local.ranked)[0], null)
  matches  = [for p in local.plans : p.id if p.name == local.selected]
}

resource "mtncloud_security_group" "web" {
  name = "${var.name}-https"
}

resource "mtncloud_security_group_rule" "https" {
  security_group_id      = mtncloud_security_group.web.id
  name                   = "allow-https"
  direction              = "ingress"
  policy                 = "accept"
  protocol               = "tcp"
  destination_port_range = "443"
  source_type            = "cidr"
  source                 = var.https_source_ipv4_cidr
  destination_type       = "instance"
  ethertype              = "IPv4"
  enabled                = true
}

resource "mtncloud_instance" "web" {
  name           = var.name
  type           = var.instance_type
  plan           = local.selected
  network_id     = try(local.networks[0].id, null)
  security_group = mtncloud_security_group.web.name
  depends_on     = [mtncloud_security_group_rule.https]

  lifecycle {
    precondition {
      condition     = length(local.networks) == 1 && try(contains(["ok", "active"], lower(trimspace(local.networks[0].status))), false)
      error_message = "Expected one matching network with status ok or active in this project."
    }
    precondition {
      condition     = (var.plan_name == null) != (var.minimum == null)
      error_message = "Specify either plan_name or minimum, exclusively."
    }
    precondition {
      condition     = local.selected != null && length(local.matches) == 1
      error_message = "No unique plan matches the name or minimum capacity. Check project sizing and disk data."
    }
  }
}
