# Verify the effective grants in MTN Cloud before assigning this role.
resource "mtncloud_role" "operators" {
  name        = "operators"
  description = "Review tenant users"

  permission_set = jsonencode({
    featurePermissions = [
      { code = "admin-users", access = "read" }
    ]
  })
}
