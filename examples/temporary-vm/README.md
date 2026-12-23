# Run an integration test on a temporary VM

Use a dedicated state per run so cleanup cannot remove shared resources.
Select an existing private test network and review the project's default
security group. This example adds no ingress rules or floating IP.

Use Terraform 1.5 or later and [configure a token file](../../docs/guides/getting-started.md)
with permission to provision, read and delete VMs in your test project.
Replace the sample inputs in a local `terraform.tfvars`. Use a unique
run ID for each job.

```hcl
group         = "MTNNG_CLOUD_AZ_1"
project       = "integration"
network_id    = 123
instance_type = "MTN-CS10"
plan_name     = "G2S4"
run_id        = "build-1042"
```

```sh
terraform init
terraform plan
terraform apply
# Run the tests from your private runner.
terraform destroy
```

In CI, run cleanup even if tests fail. Keep the same state and inputs until
cleanup succeeds. The VM requests shutdown after one day and expiry after
two as a fallback. Verify the dates in MTN Cloud. A later apply can recreate
an expired VM, so exclude completed runs from recurring applies.
