# Add the user from the mtncloud_user example without granting sudo access.
resource "mtncloud_user_group" "platform" {
  name         = "platform"
  description  = "Platform engineers"
  sudo_access  = false
  server_group = "platform"
  user_ids     = [mtncloud_user.jdoe.id]
}
