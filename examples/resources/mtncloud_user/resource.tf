# Terraform 1.11+. Increase password_wo_version on each update.
resource "mtncloud_role" "operators" {
  name = "operators"
}

resource "mtncloud_user" "jdoe" {
  username            = "jdoe"
  email               = "jdoe@example.com"
  password_wo         = var.user_password
  password_wo_version = 1

  first_name = "Jane"
  last_name  = "Doe"
  role_ids   = [mtncloud_role.operators.id]
}

variable "user_password" {
  type      = string
  sensitive = true
  ephemeral = true
}
