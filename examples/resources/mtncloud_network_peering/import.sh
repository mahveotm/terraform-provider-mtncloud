# Full mesh
terraform import mtncloud_network_peering.mesh mesh

# Hub and spoke with hub router 42
terraform import mtncloud_network_peering.private private/42
