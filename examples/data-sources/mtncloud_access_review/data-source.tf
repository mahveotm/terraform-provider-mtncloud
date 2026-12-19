# Replace the IDs with your tenant, roles and independent access roster.
data "mtncloud_access_review" "payments" {
  tenant_id         = 7001
  expected_user_ids = [123, 456]
  incompatible_role_pairs = [
    { role_a = 41, role_b = 53 }
  ]
  require_effective_permissions = true
  forbidden_feature_pairs = [{
    first  = { code = "admin-users", access = "full" }
    second = { code = "operations-approvals", access = "full" }
  }]

  lifecycle {
    postcondition {
      condition     = self.complete && length(self.conflicts) == 0
      error_message = "Resolve the access review gaps and separation of duties conflicts before promotion."
    }
  }
}
