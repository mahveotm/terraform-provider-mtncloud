# Prepare a Linux worker when it starts

This example creates a shell task, a provisioning workflow and one VM.
The `postProvision` task checks for `awk` and creates a small CSV of sample
build results. It leaves an existing file intact.

Use Terraform 1.5 or later and a provider build from this checkout. Choose a
Linux image with `sh`, `install` and `awk`. The network must allow the MTN
management agent to connect. Review the default security group and the
[script](prepare.sh) before granting it elevated access on the new VM.

Supply `MTN_CLOUD_TOKEN` through the environment. Adapt these values in
`terraform.tfvars` in this directory, using a dedicated state.

```hcl
group         = "MTNNG_CLOUD_AZ_1"
project       = "integration"
network_id    = 123
instance_type = "MTN-CS10"
plan_name     = "G2S4"
```

```sh
terraform init
terraform plan
terraform apply
terraform output -raw worker_id
```

Check the workflow history in MTN Cloud and confirm that
`/var/lib/report-example/results.csv` contains three lines on the VM.
A running VM alone does not confirm that the task succeeded. If MTN rejects
inline script content, use an approved repository source as described in
the [task reference](../../docs/resources/task.md).

Use the worker ID in the [batch example](../scheduled-batch-processing).
Changes to the script apply to future provisioning runs. Remove any jobs
targeting this worker before running `terraform destroy` here. Destroying
the VM removes its local sample data.
