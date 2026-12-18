# Without project filters all visible groups are included.
data "mtncloud_security_groups" "example" {}

# Resolve the provider project and return its default group's cloud UUID.
data "mtncloud_security_groups" "default" {
  use_provider_project = true
  exact_name           = "default"
}

output "default_security_group_uuid" {
  value = one(data.mtncloud_security_groups.default.security_groups[*].external_id)
}
