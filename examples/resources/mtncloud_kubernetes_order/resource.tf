resource "mtncloud_kubernetes_order" "web" {
  name                = "private-web"
  group               = "engineering"
  resource_pool       = "production"
  network_id          = 123
  plan                = "G2S2"
  root_volume_size_gb = 20
  control_plane_count = 1
  worker_count        = 2
  worker_plan         = "G2S4"
  cni_provider        = "Flannel"
  security_groups     = ["cluster"]
}
