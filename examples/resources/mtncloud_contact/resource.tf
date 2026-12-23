# Use an approved address that your team monitors.
resource "mtncloud_contact" "oncall" {
  name          = "on-call"
  email_address = "oncall@example.org"
}
