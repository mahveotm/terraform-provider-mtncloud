# Review role conflicts and reconcile privileged activity

Check a roster for incompatible role assignments and reconcile a fixed
past activity window with independent approvals. Source the roster, role
pairs and event IDs from an access review outside Terraform.

## Run a read-only review

Use Terraform 1.11 or later. Give the review principal read access to the
authenticated identity, tenant users, roles, effective permissions and activity.
Set `MTN_CLOUD_TOKEN_FILE` to a protected token file. Verify the console
endpoint and supply the expected tenant ID independently of the token.

Save the following as `/secure/review.tfvars` outside the repository.
Replace the sample values with independently verified inputs.

```hcl
tenant_id         = 1001
expected_user_ids = [2001, 2002]
incompatible_role_pairs = [
  { role_a = 301, role_b = 302 }
]
window = {
  start = "2026-01-01T00:00:00Z"
  end   = "2026-01-01T00:59:59Z"
}
approved_event_ids = []
```

Run the review from an isolated copy of this directory.

```sh
terraform init
terraform plan -input=false -var-file=/secure/review.tfvars
```

Use lowercase UUIDs for event IDs. An empty approval list expects no events.
The plan fails on conflicts, incomplete evidence, missing expected users,
missing approved events or unapproved events. A passing plan reports the number of approvals.
Current assignments cannot establish historical privileges or log retention.

## Cleanup

No MTN resources are created. Use an isolated working copy. Restrict access
to state, inputs and plan output because they can contain tenant details.
Remove the temporary copy and local review artifacts after the check.
