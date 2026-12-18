# Substitute verified IDs from your own deployment. Omit order_id and
# execution_id for direct inspection without workflow correlation.
data "mtncloud_app" "database" {
  id                    = 42
  order_id              = 100
  execution_id          = 101
  network_id            = 7
  expected_instance_ids = [201, 202, 203]
}

output "membership_changes" {
  value = {
    added   = data.mtncloud_app.database.added_instance_ids
    missing = data.mtncloud_app.database.missing_instance_ids
  }
}
