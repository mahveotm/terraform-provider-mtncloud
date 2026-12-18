# Lists visible groups independently of provider placement defaults.
data "mtncloud_groups" "available" {}

output "clouds_by_group_id" {
  value = { for g in data.mtncloud_groups.available.groups : g.id => g.cloud_ids }
}
