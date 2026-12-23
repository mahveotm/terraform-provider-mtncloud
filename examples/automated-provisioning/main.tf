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

resource "mtncloud_task" "prepare" {
  name              = "prepare-report-worker"
  type              = "shell"
  source_type       = "url"
  content_path      = "https://raw.githubusercontent.com/mahveotm/terraform-provider-mtncloud/b965ad4e167e2e0d6fe91f305f3de863d9cdc1ed/examples/automated-provisioning/prepare.sh"
  execute_target    = "resource"
  sudo              = true
  continue_on_error = false
  visibility        = "private"
}

resource "mtncloud_workflow" "bootstrap" {
  name       = "bootstrap-report-worker"
  type       = "provision"
  platform   = "linux"
  visibility = "private"

  task {
    task_id = tonumber(mtncloud_task.prepare.id)
    phase   = "postProvision"
  }
}

resource "mtncloud_instance" "worker" {
  name          = "report-worker-01"
  type          = var.instance_type
  plan          = var.plan_name
  network_id    = var.network_id
  install_agent = true
  workflow_id   = tonumber(mtncloud_workflow.bootstrap.id)
}

output "worker_id" {
  value = tonumber(mtncloud_instance.worker.id)
}
