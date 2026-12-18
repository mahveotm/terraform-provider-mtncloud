# Configure placement_policy_file and placement_policy_sha256 on the provider.
data "mtncloud_placement_review" "payments" {
  project_ids = [201]

  lifecycle {
    postcondition {
      condition     = self.complete && length(self.exceptions) == 0
      error_message = "Resolve unverified or unapproved payments infrastructure before promotion."
    }
  }
}
