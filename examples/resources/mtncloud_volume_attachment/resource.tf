# Use the volume from the mtncloud_volume example. Replace 123 with the server ID.
resource "mtncloud_volume_attachment" "data" {
  server_id = 123
  volume_id = tonumber(mtncloud_volume.data.id)
}
