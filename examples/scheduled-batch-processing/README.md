# Run a daily batch report

Two jobs share a [read-only shell task](summary.sh) on one existing Linux
worker. Run the manual job first. The scheduled job starts disabled.

Use the [provisioning example](../automated-provisioning) or supply an
existing worker with a connected MTN agent, `awk` and a readable
`/var/lib/report-example/results.csv`. The script expects a headerless
file with one build ID and status per line, as in this sample.

```csv
build-01,ok
build-02,failed
build-03,ok
```

MTN fetches [`summary.sh`](https://raw.githubusercontent.com/mahveotm/terraform-provider-mtncloud/b965ad4e167e2e0d6fe91f305f3de863d9cdc1ed/examples/scheduled-batch-processing/summary.sh)
from a pinned GitHub commit using `source_type = "url"`.
The task runner needs HTTPS access to
`raw.githubusercontent.com`. Review the script at the configured URL
before applying. Local edits take effect only after you publish a new
commit and update `content_path`. For a connected private repository,
use `source_type = "repository"`, set `repository_id` and `content_ref`,
and use `examples/scheduled-batch-processing/summary.sh` as the path.

Use Terraform 1.5 or later and [configure a token file](../../docs/guides/getting-started.md)
with permission to read the worker and manage tasks, schedules and jobs.
Use a separate state from the worker. Choose a group with one cloud and
adapt these inputs in `terraform.tfvars`. The lookup checks that the
worker is visible in the selected project.

```hcl
group     = "MTNNG_CLOUD_AZ_1"
project   = "integration"
worker_id = 123
```

1. Run `terraform init`, then `terraform plan`. Expect a task, a schedule
   and two jobs. Check the target ID, then run `terraform apply`.
2. Run `report-manual` from MTN Cloud. For the sample above the job should
   print `total=3 ok=2 failed=1`. Empty files and malformed rows fail the job.
3. After verifying the manual output, add `enable_schedule = true` to the variables file
   and apply again.
   Check that `report-schedule` runs daily at 02:00 in `Africa/Lagos`.
   Each run reads the entire file. The task never modifies the input.
4. Set `enable_schedule = false` and apply to pause future runs. Run
   `terraform destroy` here to remove both jobs, the schedule and the task.
   The existing worker stays in place.

Keep credentials and real input data out of task content and job output.
