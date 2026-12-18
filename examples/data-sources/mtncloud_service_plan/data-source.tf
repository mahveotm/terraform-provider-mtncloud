data "mtncloud_service_plan" "small" {
  name          = "G2S4"
  group         = "MTNNG_CLOUD_AZ_1"
  type          = "MTN-CS10"
  resource_pool = "my-project"
}
