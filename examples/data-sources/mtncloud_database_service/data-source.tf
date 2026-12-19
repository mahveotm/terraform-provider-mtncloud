# Pin IDs recorded at delivery. Use the original baseline across refreshes.
data "mtncloud_database_service" "orders" {
  product               = "managed_database"
  name                  = "orders"
  order_id              = 100
  execution_id          = 101
  network_id            = 7
  expected_app_id       = 42
  node_count            = 3
  expected_instance_ids = [201, 202, 203]
  include_snapshots     = true

  lifecycle {
    postcondition {
      condition     = self.provisioning_status == "running" && length(self.nodes) == 3 && alltrue([for n in self.nodes : n.snapshot_count > 0])
      error_message = "Verify database membership and recovery points before maintenance."
    }
  }
}
