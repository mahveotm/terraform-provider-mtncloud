resource "mtncloud_network_domain" "corp" {
  name        = "corp.example.org"
  fqdn        = "corp.example.org"
  description = "Corporate DNS domain"
  visibility  = "private"
  active      = true
}
