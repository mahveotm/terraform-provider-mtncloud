resource "mtncloud_mos_object" "page" {
  exclusive_writer = true
  bucket           = mtncloud_mos_bucket.assets.name
  key              = "web/index.html"
  source           = "${path.module}/index.html"
  sha256           = filesha256("${path.module}/index.html")
}
