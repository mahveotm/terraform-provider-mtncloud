# Replace the email address and select the specific check to monitor.
resource "mtncloud_contact" "oncall" {
  name          = "on-call"
  email_address = "oncall@example.org"
}

resource "mtncloud_monitoring_alert" "page_oncall" {
  name         = "page-on-call"
  all_checks   = false
  check_ids    = [123] # Existing monitoring check ID.
  min_severity = "critical"
  contact_ids  = [tonumber(mtncloud_contact.oncall.id)]
}
