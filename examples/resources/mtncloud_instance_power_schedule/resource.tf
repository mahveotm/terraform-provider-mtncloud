# Use the office schedule from the mtncloud_power_schedule example.
variable "existing_vm_id" {
  type = string
}

resource "mtncloud_instance_power_schedule" "app" {
  instance_id       = var.existing_vm_id
  power_schedule_id = mtncloud_power_schedule.office.id
}
