# Set webUrl to an HTTPS endpoint you control. Choose a supported check interval.
resource "mtncloud_monitoring_check" "home" {
  name           = "home-page"
  check_type     = "webGetCheck"
  description    = "Front door health"
  severity       = "critical"
  check_interval = 120000 # milliseconds

  config = jsonencode({
    webUrl = "https://www.example.org/health"
  })
}
