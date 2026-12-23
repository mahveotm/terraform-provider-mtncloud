# Check tenant and placement approvals

Pin the expected account and allowed operators. Review visible
infrastructure in the selected projects against an approved placement policy.

## Run a read-only review

Use Terraform 1.11 or later. Give the review principal read access to the
authenticated identity, projects, networks, VMs and storage registrations.
Set `MTN_CLOUD_TOKEN_FILE` to a protected token file. Verify the console
endpoint and supply the expected tenant ID independently of the token.

Save the following as `/secure/review.tfvars` outside the repository.
Replace the sample values with independently verified inputs.

```hcl
tenant_id     = 1001
principal_ids = [2001]
project_ids   = [101]
policy_file   = "/secure/approved-placement.json"
policy_sha256 = "replace_with_independently_approved_sha256"
```

Run the review from an isolated copy of this directory.

```sh
terraform init
terraform plan -input=false -var-file=/secure/review.tfvars
```

Use the [placement policy format](../../docs/index.md#tenant-and-placement-controls).
Map every visible storage origin to an approved project. A registration
with no mapping cannot be excluded from the review even when you select
a single project. Do not generate approvals from inventory.
Pin the policy digest from the approval record independently of the input file.
A successful plan reports an observation count. A changed digest, wrong
principal or unapproved placement must block promotion. The review covers
only objects visible to the principal.

## Cleanup

No MTN resources are created. Use an isolated working copy. Restrict access
to state, inputs and plan output because they can contain tenant details.
Remove the temporary copy and local review artifacts after the check.
