# Rotate a disabled test credential

Use Terraform 1.11 or later and a dedicated MTN tenant. This example creates
one disabled username/password credential. It reads an existing Cypher
string through an ephemeral resource and sends it through `password_wo`.
It grants no access to applications and creates no compute resources.

## Prepare the tenant

Use a short-lived token with identity, Cypher read and credential management
permissions. Set `MTN_CLOUD_TOKEN_FILE` to its protected local path. Choose a
unique disposable name and publish a synthetic string outside Terraform at
`secret/<rotation_name>/v1`. The provider supplies the `secret/` prefix.
Never enter the password in a Terraform variable file, output or command.
Protect the state and plans because they still contain identifiers.

## Create and rotate

From this directory, set the expected tenant ID and the name used above.
Keep each Cypher version immutable and available through cleanup.

```sh
export TF_VAR_tenant_id='<test tenant ID>'
export TF_VAR_rotation_name='<unique lowercase test name>'
export TF_VAR_password_version=1
terraform init
terraform plan -out=create.tfplan
terraform apply create.tfplan
terraform output credential_id
```

Publish a different synthetic string at `secret/<rotation_name>/v2`.
A plan while the version is still 1 should show no changes. Advance the
version to select the new source and request an update in place.

```sh
export TF_VAR_password_version=2
terraform plan -out=rotate.tfplan
terraform apply rotate.tfplan
terraform output credential_id
terraform plan -detailed-exitcode
```

Review both plans before applying. Expect the same credential ID and a
final exit code of 0. A lower version should fail planning. Increase the
version for any subsequent change, including metadata updates. The API
masks the password, so an empty plan alone cannot confirm a downstream
login. Rotating a credential does not update the service that consumes it.

## Clean up

Run `terraform destroy` with the current version still selected. Check that
the credential ID is absent from MTN and `terraform state list` is empty.
Remove only the two disposable Cypher entries you published and dispose
of the saved plans securely. Terraform never owns those Cypher entries.
