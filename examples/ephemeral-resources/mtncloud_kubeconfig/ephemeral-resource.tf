data "mtncloud_kubernetes_cluster" "web" {
  id              = 123
  include_updates = true
}

ephemeral "mtncloud_kubeconfig" "web" {
  cluster_id   = data.mtncloud_kubernetes_cluster.web.id
  cluster_uuid = data.mtncloud_kubernetes_cluster.web.uuid
}
