# Prepare a Linux worker when it starts

This example creates a shell task, a provisioning workflow and one VM.
The `postProvision` task checks for `awk` and creates a small CSV of sample
build results. It leaves an existing file intact.

MTN fetches [`prepare.sh`](https://raw.githubusercontent.com/mahveotm/terraform-provider-mtncloud/b965ad4e167e2e0d6fe91f305f3de863d9cdc1ed/examples/automated-provisioning/prepare.sh)
from a pinned GitHub commit using `source_type = "url"`.
The task runner needs HTTPS access to
`raw.githubusercontent.com`. Review the script at the configured URL
before applying. Local edits take effect only after you publish a new
commit and update `content_path`. For a connected private repository,
use `source_type = "repository"`, set `repository_id` and `content_ref`,
and use `examples/automated-provisioning/prepare.sh` as the path.

Use Terraform 1.5 or later and [configure a token file](../../docs/guides/getting-started.md)
with permission to manage tasks, workflows and VMs. Choose an existing
private network in a test project and a Linux image with `sh`, `install`
and `awk`. The network must allow the MTN management agent to connect.
Review the default security group and the [script](prepare.sh) before
granting it elevated access on the new VM.

Use a dedicated state. Adapt these values in `terraform.tfvars`.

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

If provisioning fails, keep the state and [reconcile the VM](../../docs/guides/recovery.md)
against MTN Cloud before retrying or destroying anything. A timeout can
leave a billable VM even if Terraform has no ID for it.

Check the workflow history in MTN Cloud and confirm that
`/var/lib/report-example/results.csv` contains three lines on the VM.
A running VM alone does not confirm that the task succeeded.

Use the worker ID in the [batch example](../scheduled-batch-processing).
Changes to the script apply to future provisioning runs. Remove any jobs
targeting this worker before running `terraform destroy` here. Destroying
the VM removes its local sample data.
