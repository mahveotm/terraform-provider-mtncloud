resource "mtncloud_monitoring_group" "first" {
  name      = "terraform-first-group"
  min_happy = 1
  severity  = "warning"
}
