resource "mtncloud_power_schedule" "office" {
  name     = "office"
  timezone = "Africa/Lagos"
  enabled  = false # Review assigned VMs before enabling.
  hours = {
    monday    = "08:30-18:00"
    tuesday   = "08:30-18:00"
    wednesday = "08:30-18:00"
    thursday  = "08:30-18:00"
    friday    = "08:30-18:00"
    saturday  = "00:00-00:00"
    sunday    = "00:00-00:00"
  }
}
