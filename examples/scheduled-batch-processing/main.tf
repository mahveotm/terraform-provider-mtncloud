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

variable "worker_id" { type = number }

variable "enable_schedule" {
  type    = bool
  default = false
}

data "mtncloud_instance" "worker" {
  id = var.worker_id
}

resource "mtncloud_task" "summary" {
  name           = "summarize-results"
  type           = "shell"
  source_type    = "url"
  content_path   = "https://raw.githubusercontent.com/mahveotm/terraform-provider-mtncloud/b965ad4e167e2e0d6fe91f305f3de863d9cdc1ed/examples/scheduled-batch-processing/summary.sh"
  execute_target = "resource"
  sudo           = false
  visibility     = "private"
}

resource "mtncloud_execute_schedule" "daily" {
  name       = "daily-report"
  cron       = "0 2 * * *"
  timezone   = "Africa/Lagos"
  visibility = "private"
}

resource "mtncloud_job" "report" {
  for_each = toset(["manual", "schedule"])

  name                = "report-${each.key}"
  task_id             = tonumber(mtncloud_task.summary.id)
  target_type         = "instance"
  targets             = [data.mtncloud_instance.worker.id]
  schedule_mode       = each.key
  execute_schedule_id = each.key == "schedule" ? tonumber(mtncloud_execute_schedule.daily.id) : null
  enabled             = each.key == "manual" || var.enable_schedule
}
