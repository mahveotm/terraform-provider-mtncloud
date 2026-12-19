# The allowlists apply to every attached group, including the project default.
data "mtncloud_instance_exposure" "ledger" {
  instance_id      = 8123
  project_id       = 201
  forbid_public_ip = true

  permitted_ingress = [
    { protocol = "tcp", ports = "5432", cidr = "10.44.8.0/24" }
  ]
  permitted_egress = [
    { protocol = "tcp", ports = "443", cidr = "10.44.20.15/32" }
  ]

  lifecycle {
    postcondition {
      condition     = self.complete && length(self.violations) == 0
      error_message = "Resolve unverified groups, rules or public exposure before promotion."
    }
  }
}
