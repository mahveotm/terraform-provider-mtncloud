# Use verified HTTPS. Keep the private key in the runner environment.
variable "leaf_path" { type = string }
variable "chain_path" { type = string }

resource "mtncloud_ssl_certificate" "site" {
  name            = "site"
  domain_name     = "www.example.org"
  certificate_pem = file(var.leaf_path)
  chain_pem       = file(var.chain_path)
  private_key_env = "MTN_CLOUD_TLS_SITE"
}
