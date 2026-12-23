variable "public_key_path" {
  type        = string
  description = "Path to the SSH public key file on the Terraform runner."
}

resource "mtncloud_key_pair" "deploy" {
  name       = "deploy"
  public_key = trimspace(file(pathexpand(var.public_key_path)))
}
