# Review a private VM’s exposure

Check every visible attached security group, including the project default,
against an approved list of flows. Public IPs are forbidden. An omitted
direction approves no flows.

## Run a read-only review

Use Terraform 1.11 or later. Give the review principal read access to the
authenticated identity, VM, group memberships and network rules.
Set `MTN_CLOUD_TOKEN_FILE` to a protected token file. Verify the console
endpoint and supply the expected tenant ID independently of the token.

Save the following as `/secure/review.tfvars` outside the repository.
Replace the sample values with independently verified inputs.

```hcl
tenant_id   = 1001
instance_id = 1002
project_id  = 101
permitted_ingress = [
  { protocol = "tcp", ports = "443", cidr = "10.20.0.0/24" }
]
permitted_egress = [
  { protocol = "tcp", ports = "443", cidr = "10.21.0.0/24" }
]
```

Run the review from an isolated copy of this directory.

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
