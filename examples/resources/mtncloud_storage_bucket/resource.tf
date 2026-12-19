resource "mtncloud_storage_bucket" "archive" {
  name                  = "my-s3-store"
  bucket_name           = "my-archive-bucket"
  access_key_wo         = var.s3_access_key
  access_key_wo_version = var.s3_key_version
  secret_key_wo         = var.s3_secret_key
  secret_key_wo_version = var.s3_key_version
  endpoint              = "https://ps1csp-s3.ict.mtn.com.ng:9021"

  create_bucket = true
}

variable "s3_access_key" {
  type      = string
  sensitive = true
  ephemeral = true
}

variable "s3_secret_key" {
  type      = string
  sensitive = true
  ephemeral = true
}

variable "s3_key_version" {
  type    = number
  default = 1
}
