resource "mtncloud_volume" "data" {
  name              = "records"
  storage_server_id = 123
  storage_group_id  = 456
  type_code         = "your-enabled-block-type"
  size_gib          = 20
}
