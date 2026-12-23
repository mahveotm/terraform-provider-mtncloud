# Use the workflow, execute schedule and tasks from their respective examples.
# Confirm the target VM and schedule before enabling the job.
resource "mtncloud_job" "nightly_maintenance" {
  name                = "nightly-maintenance"
  workflow_id         = mtncloud_workflow.maintenance.id
  schedule_mode       = "schedule"
  execute_schedule_id = mtncloud_execute_schedule.nightly.id
  target_type         = "instance"
  targets             = [123]
  enabled             = false
}

# Run the deploy task manually on VMs with the web label.
resource "mtncloud_job" "adhoc_deploy" {
  name           = "adhoc-deploy"
  task_id        = mtncloud_task.deploy.id
  schedule_mode  = "manual"
  target_type    = "instance-label"
  instance_label = "web"
}
