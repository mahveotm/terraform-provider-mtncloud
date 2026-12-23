terraform {
  required_version = ">= 1.6"
  required_providers {
    mtncloud = {
      source  = "mahveotm/mtncloud"
      version = ">= 0.6.5, < 0.8.0"
    }
  }
}

provider "mtncloud" {}

variable "instance_id" {
  type        = string
  description = "Numeric ID of the existing VM in the authenticated tenant."
  nullable    = false
}

variable "description" {
  type        = string
  description = "Leave unset during import. Set only when ready to manage the description."
  default     = null
}

resource "mtncloud_instance_settings" "app" {
  instance_id = var.instance_id
  description = var.description
}

import {
  to = mtncloud_instance_settings.app
  id = var.instance_id
}
