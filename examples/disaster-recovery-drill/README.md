# Rehearse a restore on a separate network

[Follow the step-by-step tutorial](../../docs/guides/backup-recovery.md) for setup, verification and cleanup.

For a two-VM exercise with signed application evidence, follow the
[PostgreSQL recovery verifier walkthrough](postgresql.md). The single-VM
standby exercise below works independently.

Prepare a standby VM, measure how long it takes to recover a known dataset,
then return the VM to standby. Terraform manages one private network and
one VM. Your restore tool supplies the backup and performs the restore.
The exercise leaves the original service and its traffic untouched.

## Prepare the standby

Use Terraform 1.5 or later. Choose a group with one cloud and a test
project with an unused `10.56.10.0/24` range, or edit the CIDR and gateway
together in [main.tf](main.tf). Review the project default security group.
The example creates no router or floating IP and disables the management
agent. Choose an image that boots offline and confirm console access.

[Configure a token file](../../docs/guides/getting-started.md) with
permission to list plans and manage networks, VMs and VM power. Use a
dedicated state and adapt these values in `terraform.tfvars`. The plan
checks the service plan name against the selected project and VM type.

```hcl
group         = "MTNNG_CLOUD_AZ_1"
project       = "recovery-test"
instance_type = "MTN-CS10"
plan_name     = "G2S4"
drill_active  = false
```

Run `terraform init`, `terraform plan` and `terraform apply`. The VM boots
once before Terraform stops it. Check `terraform output recovery_status`
and confirm the VM has only the intended private interface. An unexpected
external address fails the postcondition after creation. Isolate the VM
before proceeding if this happens.

## Run the exercise

1. Select a synthetic backup and record its checksum, the latest known
   record timestamp and your recovery targets. Arrange an approved offline
   transfer path or use an image with the sample archive already staged.
2. Set `drill_active = true`. Review `terraform plan` for an in-place start
   with no replacements. Record the start time and run `terraform apply`.
3. From the console, verify the backup against the original checksum.
   Restore to a fresh location. Check the record count and newest record,
   then run a representative read through the restored application.
4. Record when that read succeeds. Compare elapsed time with your recovery
   time objective. Compare the newest recovered record with the simulated
   outage time to assess the recovery point. A successful boot alone does
   not complete the drill.
5. Set `drill_active = false` and apply. Confirm the VM has stopped. Stopping
   retains local data and may incur storage charges. To remove the VM and
   network, save the exercise results elsewhere and run `terraform destroy`
   in this directory.

Use a fresh restore destination each time so an earlier run cannot mask
missing files. This exercise does not test site failover or replication.
