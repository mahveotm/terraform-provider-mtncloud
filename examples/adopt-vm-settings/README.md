# Adopt an existing VM

Use Terraform 1.6 or later for the variable in the `import` block. Follow
the [VM adoption tutorial](../../docs/guides/adoption.md) in a dedicated
directory. Supply only `instance_id` for the first plan. Verify
one import and no remote changes before applying. Set `description` later
to manage that field. Removing the settings resource leaves the VM intact.
