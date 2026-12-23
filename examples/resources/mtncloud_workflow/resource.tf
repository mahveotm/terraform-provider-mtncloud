# This workflow runs the deploy and notify tasks from the mtncloud_task example.
resource "mtncloud_workflow" "maintenance" {
  name = "nightly-maintenance"
  type = "operation"

  task {
    task_id = mtncloud_task.deploy.id
    phase   = "operation"
  }
  task {
    task_id = mtncloud_task.notify.id
    phase   = "operation"
  }
}

# Use the configure task from the same example after provisioning a Linux VM.
resource "mtncloud_workflow" "provision" {
  name     = "web-provision"
  type     = "provision"
  platform = "linux"

  task {
    task_id = mtncloud_task.configure.id
    phase   = "postProvision"
  }
}
