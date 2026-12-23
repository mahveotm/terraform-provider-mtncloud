terraform {
  required_version = ">= 1.5"
  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = ">= 0.6.5, < 0.8.0"
    }
  }
}

variable "network_id" {
  description = "An existing private MTN network with one subnet."
  type        = number
}

variable "backend_port" {
  description = "TCP port on which each backend serves HTTP."
  type        = number
  default     = 8080
  validation {
    condition     = var.backend_port == floor(var.backend_port) && var.backend_port >= 1 && var.backend_port <= 65535
    error_message = "Use an integer port from 1 to 65535."
  }
}

variable "backends" {
  description = "Stable server names mapped to private IPv4 addresses serving HTTP."
  type        = map(string)
  validation {
    condition = length(var.backends) > 0 && length(distinct(values(var.backends))) == length(var.backends) && alltrue([
      for name, ip in var.backends : trimspace(name) != "" && can(cidrnetmask("${ip}/32")) && can(regex("^(10\\.|172\\.(1[6-9]|2[0-9]|3[01])\\.|192\\.168\\.)", ip))
    ])
    error_message = "Supply at least one named backend. Use a distinct private IPv4 address for each server."
  }
}

resource "mtncloud_load_balancer" "web" {
  network_id = var.network_id
  name       = "private-web"
}

resource "mtncloud_load_balancer_pool" "web" {
  network_id       = var.network_id
  load_balancer_id = mtncloud_load_balancer.web.id
  name             = "private-web-pool"
  protocol         = "TCP"
  algorithm        = "ROUND_ROBIN"
}

resource "mtncloud_load_balancer_health_monitor" "web" {
  network_id       = var.network_id
  load_balancer_id = mtncloud_load_balancer.web.id
  pool_id          = mtncloud_load_balancer_pool.web.id
  name             = "private-web-check"
  type             = "TCP"
  delay            = 6
  timeout          = 3
  max_retries      = 2
}

resource "mtncloud_load_balancer_member" "web" {
  for_each         = var.backends
  network_id       = var.network_id
  load_balancer_id = mtncloud_load_balancer.web.id
  pool_id          = mtncloud_load_balancer_pool.web.id
  name             = each.key
  address          = each.value
  port             = var.backend_port
  weight           = 1
}

resource "mtncloud_load_balancer_listener" "web" {
  network_id       = var.network_id
  load_balancer_id = mtncloud_load_balancer.web.id
  name             = "private-web-http"
  protocol         = "TCP"
  port             = 80
  default_pool_id  = mtncloud_load_balancer_pool.web.id
  depends_on       = [mtncloud_load_balancer_member.web, mtncloud_load_balancer_health_monitor.web]
}

output "vip" {
  value = mtncloud_load_balancer.web.vip_address
}

output "backend_status" {
  value = { for name, member in mtncloud_load_balancer_member.web : name => member.operating_status }
}

check "backend_health" {
  assert {
    condition     = alltrue([for member in mtncloud_load_balancer_member.web : member.operating_status == "ONLINE"])
    error_message = "Some backends are not ONLINE. Refresh after the monitor has run, then check backend_status, the service port and firewall rules."
  }
}
