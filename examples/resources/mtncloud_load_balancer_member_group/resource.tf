resource "mtncloud_load_balancer_member_group" "web" {
  network_id       = 123
  load_balancer_id = "lb-id"
  pool_id          = "pool-id"
  # For cluster workers, use "cluster:42:kube-worker".
  target = "instance:456"
  port   = 8080
  weight = 1
}
