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

variable "network_id" { type = number }
variable "instance_type" { type = string }
variable "plan_name" { type = string }

variable "zones" {
  type = tuple([string, string])
  validation {
    condition     = alltrue([for z in var.zones : trimspace(z) != "" && z == trimspace(z)]) && var.zones[0] != var.zones[1]
    error_message = "Supply two distinct MTN placement names without surrounding whitespace."
  }
}

variable "gateway_ip" {
  description = "Private IPv4 source address seen by the VMs after any gateway NAT."
  type        = string
  validation {
    condition     = can(cidrnetmask("${var.gateway_ip}/32")) && can(regex("^(10\\.|172\\.(1[6-9]|2[0-9]|3[01])\\.|192\\.168\\.)", var.gateway_ip))
    error_message = "Supply one RFC 1918 IPv4 gateway address without a prefix length."
  }
}

resource "mtncloud_security_group" "api" {
  name   = "internal-api"
  active = true
}

resource "mtncloud_security_group_rule" "gateway" {
  security_group_id      = mtncloud_security_group.api.id
  name                   = "gateway-to-api"
  direction              = "ingress"
  policy                 = "accept"
  protocol               = "tcp"
  destination_port_range = "443"
  source_type            = "cidr"
  source                 = "${var.gateway_ip}/32"
  destination_type       = "instance"
  ethertype              = "IPv4"
  enabled                = true
}

resource "mtncloud_instance" "api" {
  count = 2

  name              = "internal-api-${count.index + 1}"
  type              = var.instance_type
  plan              = var.plan_name
  availability_zone = var.zones[count.index]
  network_id        = var.network_id
  security_group    = mtncloud_security_group.api.name
  install_agent     = false
  labels            = ["api", "internal"]

  depends_on = [mtncloud_security_group_rule.gateway]

  lifecycle {
    precondition {
      condition     = contains(data.mtncloud_networks.project.networks[*].id, var.network_id)
      error_message = "The network ID must be visible in the selected project."
    }
    postcondition {
      condition     = self.external_ip == null || self.external_ip == ""
      error_message = "MTN reported an external IP. Isolate the VM and investigate before continuing."
    }
  }
}
