# Configure group and project on the provider and choose a matching VM type,
# service plan and network. This VM uses the project's default security group.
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

  # labels_all and tags_all include any provider defaults.
  labels = ["web"]
  tags   = { role = "web" }
}
