# Use a tenant-scoped principal. Approvals come from an external review.
variable "approved_event_ids" {
  type     = set(string)
  nullable = false
}

data "mtncloud_privileged_activity" "payments" {
  tenant_id          = 41
  start              = "2026-01-01T00:00:00Z"
  end                = "2026-01-01T23:59:59.999Z"
  approved_event_ids = var.approved_event_ids

  lifecycle {
    postcondition {
      condition     = self.complete && length(self.unapproved_event_ids) == 0 && length(self.missing_event_ids) == 0
      error_message = "Investigate activity gaps and reconcile the observed events with the approved event IDs."
    }
  }
}
