terraform {
  required_version = ">= 1.5"
  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = "~> 0.6.0"
    }
  }
}

provider "mtncloud" {}

variable "network_id" { type = number }
variable "pool_name" { type = string }
variable "backends" {
  type = map(string)
  validation {
    condition     = length(var.backends) >= 2
    error_message = "Provide at least two private HTTPS backends."
  }
}

data "mtncloud_load_balancer_floating_ip_pools" "available" {
  network_id = var.network_id
}

resource "mtncloud_load_balancer" "web" {
  name       = "public-web"
  network_id = var.network_id
}

resource "mtncloud_load_balancer_pool" "web" {
  network_id       = var.network_id
  load_balancer_id = mtncloud_load_balancer.web.id
  name             = "https"
  protocol         = "HTTPS"
  algorithm        = "ROUND_ROBIN"
}

resource "mtncloud_load_balancer_member" "web" {
  for_each         = var.backends
  network_id       = var.network_id
  load_balancer_id = mtncloud_load_balancer.web.id
  pool_id          = mtncloud_load_balancer_pool.web.id
  name             = each.key
  address          = each.value
  weight           = 1
  port             = 443
}

resource "mtncloud_load_balancer_listener" "web" {
  network_id       = var.network_id
  load_balancer_id = mtncloud_load_balancer.web.id
  name             = "https"
  protocol         = "HTTPS"
  port             = 443
  default_pool_id  = mtncloud_load_balancer_pool.web.id
  depends_on       = [mtncloud_load_balancer_member.web]
}

resource "mtncloud_load_balancer_floating_ip" "web" {
  network_id       = var.network_id
  load_balancer_id = mtncloud_load_balancer.web.id
  pool_id          = one([for p in data.mtncloud_load_balancer_floating_ip_pools.available.pools : p.id if p.name == var.pool_name])
  depends_on       = [mtncloud_load_balancer_listener.web]
}

output "public_address" {
  value = mtncloud_load_balancer_floating_ip.web.address
}
