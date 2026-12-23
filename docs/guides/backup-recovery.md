---
page_title: "Tutorial - Restore a backup on an isolated VM"
description: "Recover a small SQLite database on a standby VM and measure data loss and recovery time."
---

# Restore a backup on an isolated VM

Recover a test order database on a private standby VM. Terraform creates the
network and controls the VM power state. SQLite creates and restores the
backup. You will verify the data with a query and measure recovery against
two example targets.

| Objective | Target | Measurement |
|---|---|---|
| Recovery point (RPO) | 15 minutes | Time from the latest recovered order to the simulated outage |
| Recovery time (RTO) | 60 minutes | Time from the outage to a successful application query |

## 1. Provision the standby

Choose a test project with room for one billable VM and disk. Check that
`10.56.10.0/24` is unused or change both the CIDR and gateway in `main.tf`.
Use an offline Linux image with console access, SQLite 3 and `sha256sum`.
Use the same tools on the runner. Arrange an approved way to transfer a
small file into the guest without adding a public address or production
route. Review default security group rules.

Use Terraform 1.5 or later and [configure a token file](getting-started.md).
From the repository root, copy the [disaster-recovery-drill example](https://github.com/mahveotm/terraform-provider-mtncloud/tree/main/examples/disaster-recovery-drill)
into a new, private directory. Keep this directory and its state until cleanup.

```sh
umask 077
lab="$HOME/mtn-labs/disaster-recovery-drill"
mkdir -p "$HOME/mtn-labs"
mkdir "$lab" && cp examples/disaster-recovery-drill/main.tf "$lab/" && cd "$lab"
```

Stop if the directory already exists. Keep the version constraints in the example.

Save your own placement and sizing values in `terraform.tfvars`. Choose
a [group and project](networking.md) and a [plan](../data-sources/plans.md)
available for the instance type in that project.

```hcl
group         = "MTNNG_CLOUD_AZ_1"
project       = "recovery-test"
instance_type = "MTN-CS10"
plan_name     = "G2S4"
drill_active  = false
```

```sh
terraform init
terraform validate
terraform plan -out=standby.plan
```

Expect two additions, a network and a VM. After review, run
`terraform apply standby.plan` and `terraform output recovery_status`.
The guest boots once before stopping. Check that it has only the intended
private interface. If the external IP check fails, isolate the VM and
investigate before transferring anything.

## 2. Capture a known recovery point

On the **runner**, use a new directory for each exercise. Keep this shell
open for the timing commands. The sample uses integer amounts in cents.

```sh
capture=$(mktemp -d)
sqlite3 -bail "$capture/source.db" <<'SQL'
CREATE TABLE orders (id INTEGER PRIMARY KEY, cents INTEGER, created_at INTEGER);
INSERT INTO orders VALUES (1, 1250, strftime('%s','now'));
INSERT INTO orders VALUES (2, 2750, strftime('%s','now'));
SQL
sqlite3 -bail "$capture/source.db" ".backup '$capture/orders.db'"
sha256sum "$capture/orders.db"
sqlite3 "$capture/source.db" 'SELECT count(*), sum(cents), max(created_at) FROM orders;'
```

Record the checksum and the result `2|4000|<timestamp>`. Use only the
backup file `orders.db` for recovery. The third field is Unix time in seconds.

## 3. Simulate the outage and restore

In `terraform.tfvars`, change `drill_active` to `true`. Run
`terraform plan -out=start.plan` and check for one in-place VM start with
no replacement. Start timing immediately before applying.

```sh
outage=$(date +%s)
terraform apply start.plan
terraform output recovery_status
```

From the **guest console**, run `umask 077`, then `restore=$(mktemp -d)`
and `echo "$restore"`. Transfer the backup into that directory as
`orders.db`. Run `sha256sum "$restore/orders.db"` and compare the entire
digest with the runner's value. Stop on any mismatch.

In the same guest shell, restore into a fresh database and read it back.

```sh
sqlite3 -bail "$restore/recovered.db" ".restore '$restore/orders.db'"
sqlite3 -bail "$restore/recovered.db" 'PRAGMA integrity_check; SELECT count(*), sum(cents), max(created_at) FROM orders;'
```

Require `ok` and the same row count, total and timestamp recorded on the
runner. If the query fails, retain the failure details and investigate the
archive and target. A running VM alone does not complete the exercise.

## 4. Measure and clean up

On the **runner**, record the finish time immediately after verifying the
query. Set `latest` to the third field returned by the restored database.

```sh
finished=$(date +%s)
read -r latest
```

Enter the timestamp and press Enter. Verify `latest <= outage <= finished`
before calculating the elapsed minutes, rounded up.

```sh
echo "RPO minutes: $(( (outage - latest + 59) / 60 ))"
echo "RTO minutes: $(( (finished - outage + 59) / 60 ))"
```

Record both results. A value over either limit fails the exercise. The
measurement includes boot, file transfer and verification. The standby
was provisioned before the outage. This drill covers the sample database
only. It does not exercise native MTN backup jobs, a whole VM restore or
site failover.

Save the results outside the guest. To keep a standby, set `drill_active`
back to `false` and review and apply the stop. Disks may still incur charges.
To remove the lab, run `terraform plan -destroy -out=remove.plan`, verify
only the standby and network are selected, then run `terraform apply remove.plan`.
Confirm the disk, VM and network are gone. Remove the temporary test files.

For signed recovery records, use the separate [PostgreSQL walkthrough](https://github.com/mahveotm/terraform-provider-mtncloud/blob/main/examples/disaster-recovery-drill/postgresql.md).
The SQLite exercise produces no signed evidence.
