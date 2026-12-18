resource "mtncloud_instance_snapshot" "before_upgrade" {
  instance_id = 123
  name        = "before-upgrade"

  lifecycle {
    prevent_destroy = true
  }
}
