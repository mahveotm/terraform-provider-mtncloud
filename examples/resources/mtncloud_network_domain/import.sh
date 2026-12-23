terraform import mtncloud_network_domain.corp 123

# If MTN Cloud omits the FQDN, supply the known value during import instead.
# Terraform keeps this unverified hint only while the API omits the value.
# terraform import mtncloud_network_domain.corp 123/corp.example.org
