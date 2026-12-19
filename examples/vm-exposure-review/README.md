# Review a private VM’s exposure

Check every visible attached security group, including the project default,
against an approved list of flows. Public IPs are forbidden. An omitted
direction approves no flows.

## Run a read-only review

Use Terraform 1.11+ and a dedicated principal with read access to the authenticated identity, VM, group memberships and network rules.
Set `MTN_CLOUD_TOKEN_FILE` to a protected token file. Verify the console
endpoint and supply the expected tenant ID independently of the token.

Adapt these illustrative values in a private file outside the repository.
Before v0.7.0 is published, use the [development checkout instructions](../../contributing/development.md#validate-review-examples-before-release)
to validate and plan with the local provider. Replace the example directory
in both commands with `examples/vm-exposure-review`.

```hcl
tenant_id   = 1001
instance_id = 1002
project_id = 101
permitted_ingress = [
  { protocol = "tcp", ports = "443", cidr = "10.20.0.0/24" }
]
permitted_egress = [
  { protocol = "tcp", ports = "443", cidr = "10.21.0.0/24" }
]
```

With v0.7.0 or later available from the Registry, run from this directory.

```sh
terraform init
terraform plan -input=false -var-file=/secure/review.tfvars
```

A strict plan fails on unexpected permits or incomplete evidence. For
investigation only, add `-var=audit_only=true` to the plan command to see
counts. Never use audit mode to authorize promotion. A project mismatch
still fails. This is a configuration review, so verify packet delivery separately.

## Cleanup

No MTN resources are created. Use an isolated working copy. Restrict access
to state, inputs and plan output because they can contain tenant details.
Remove the temporary copy and local review artifacts after the check.
