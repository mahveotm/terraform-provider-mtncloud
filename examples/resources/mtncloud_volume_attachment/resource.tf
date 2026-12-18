resource "mtncloud_volume_attachment" "data" {
  server_id = 123
  volume_id = tonumber(mtncloud_volume.data.id)
}
