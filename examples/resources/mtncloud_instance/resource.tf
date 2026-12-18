# Minimal instance: group, resource_pool, and security_group ("default") are
# inherited from the provider / defaulted. labels/tags merge with provider defaults.
resource "mtncloud_instance" "web" {
  name       = "web-01"
  type       = "MTN-CS10"
  plan       = "G2S4"
  network_id = 123 # Replace with an active network ID in this project.

  # Optional settings for a second network, a data disk and a public IP.
  # additional_network_ids = [124]
  # data_volumes          = [{ name = "logs", size_gb = 25 }]
  # floating_ip_pool      = "public"
  # power_state           = "running"

  labels = ["web"]          # effective labels_all = ["terraform", "web"]
  tags   = { role = "web" } # tags_all merges provider default_tags
}
