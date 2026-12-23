action "mtncloud_kubernetes_change" "workers" {
  config {
    cluster_id      = 123
    cluster_uuid    = "verified-uuid"
    current_version = "1.30"
    worker_group    = "workers"
    min_workers     = 2
    max_workers     = 5
    confirm         = "SCALE 123/2/5"
  }
}
