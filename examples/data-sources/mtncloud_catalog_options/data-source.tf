# Replace the placement with your group and project, or set provider defaults.
data "mtncloud_catalog_options" "cache_plans" {
  item_code     = "Valkey01"
  field         = "plan"
  group         = "MTNNG_CLOUD_AZ_1"
  resource_pool = "my-project"
}

output "cache_plans" {
  value = data.mtncloud_catalog_options.cache_plans.options
}

# Supply non-secret upstream form values for dependent choices.
data "mtncloud_catalog_options" "postgres_versions" {
  item_code   = "MDBS001"
  field       = "pgVersion"
  form_values = { db_engine = "postgres" }
}
