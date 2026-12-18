variable "existing_vm_id" {
  type = string
}

resource "mtncloud_instance_settings" "app" {
  instance_id = var.existing_vm_id
  description = "Payments API"
  # Existing labels, tags and power state remain unmanaged.
}
