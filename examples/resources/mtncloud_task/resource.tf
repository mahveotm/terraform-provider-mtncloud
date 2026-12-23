# Supply a reviewed, idempotent shell script. Terraform saves its contents in state.
variable "script_path" {
  type = string
}
resource "mtncloud_task" "deploy" {
  name           = "deploy-app"
  type           = "shell"
  source_type    = "local"
  content        = file(var.script_path)
  execute_target = "resource"
  sudo           = false
  retryable      = true
  retry_count    = 3
}

# Replace the Git integration ID and reference with an approved playbook source.
resource "mtncloud_task" "configure" {
  name     = "configure-web"
  type     = "ansible"
  git_id   = 12
  git_ref  = "main"
  playbook = "site.yml"
  tags     = "web"
}

# Email notification task.
resource "mtncloud_task" "notify" {
  name          = "notify-ops"
  type          = "email"
  source_type   = "local"
  content       = "<p>Provisioning complete.</p>"
  email_address = "ops@example.com"
  subject       = "Deployment finished"
}

# Encode custom attributes as a JSON object for the write_attributes task.
resource "mtncloud_task" "tag" {
  name       = "tag-environment"
  type       = "write_attributes"
  attributes = jsonencode({ environment = "production" })
}

# Supply the name of an existing operational workflow to run as a task.
data "mtncloud_workflow" "ops" {
  name = "operational-maintenance"
}

resource "mtncloud_task" "run_ops" {
  name                    = "run-ops-workflow"
  type                    = "nested_workflow"
  operational_workflow_id = data.mtncloud_workflow.ops.id
}
