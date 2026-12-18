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

Use Terraform 1.5 or later with a provider build from this checkout.
Set `MTN_CLOUD_TOKEN` in the environment and use a separate state from
the worker. Adapt these inputs in `terraform.tfvars`. The instance lookup
checks that the worker is visible in the selected project.

```hcl
group     = "MTNNG_CLOUD_AZ_1"
project   = "integration"
worker_id = 123
```

1. Run `terraform init`, then `terraform plan`. Expect a task, a schedule
   and two jobs. Check the target ID, then run `terraform apply`.
2. Run `report-manual` from MTN Cloud. For the sample above the job should
   print `total=3 ok=2 failed=1`. Empty files and malformed rows fail the job.
3. Add `enable_schedule = true` to the variables file and apply again.
   Check that `report-schedule` runs daily at 02:00 in `Africa/Lagos`.
   Each run reads the entire file. The task never modifies the input.
4. Set `enable_schedule = false` and apply to pause future runs. Run
   `terraform destroy` here to remove both jobs, the schedule and the task.
   The existing worker stays in place.

Keep credentials and real input data out of task content and job output.
If MTN rejects inline script content, use an approved repository source
as described in the [task reference](../../docs/resources/task.md).
