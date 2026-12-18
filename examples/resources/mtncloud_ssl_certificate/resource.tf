# Use verified HTTPS. Keep the private key in the runner environment.
resource "mtncloud_ssl_certificate" "site" {
  name            = "site"
  domain_name     = "www.example.org"
  certificate_pem = file("leaf.pem")
  chain_pem       = file("chain.pem")
  private_key_env = "MTN_CLOUD_TLS_SITE"
}
