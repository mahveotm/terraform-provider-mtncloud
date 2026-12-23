# Use the bucket from the mtncloud_mos_bucket example.
# Confirm that no other process writes this object key.
variable "page_path" {
  type        = string
  description = "Path to a local HTML file available at plan and apply."
}

resource "mtncloud_mos_object" "page" {
  exclusive_writer = true
  bucket           = mtncloud_mos_bucket.assets.name
  key              = "web/index.html"
  source           = var.page_path
  sha256           = filesha256(var.page_path)
}
