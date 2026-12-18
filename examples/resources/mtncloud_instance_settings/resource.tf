variable "existing_vm_id" {
  type = string
}

resource "mtncloud_instance_settings" "app" {
  instance_id = var.existing_vm_id
  description = "Payments API"
  # Existing labels, tags and power state remain unmanaged.
}

# Apply disruptive changes one at a time on a running single-server VM.
# Set plan only on a VM without extra disks or network interfaces.
# Back up disks before enlarging them and grow the filesystem separately.
# To release a managed IP set floating_ip_pool = "" before removing the field.
# Omission and destroy both leave the live configuration in place.
