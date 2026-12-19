data "mtncloud_kubernetes_clusters" "visible" {}

output "kubernetes_clusters_by_id" {
  value = { for item in data.mtncloud_kubernetes_clusters.visible.kubernetes_clusters : item.id => item.status }
}
