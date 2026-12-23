---
page_title: "Tutorial - Connect three private application tiers"
description: "Build three subnets, route between them and test which TCP connections succeed."
---

# Connect three private application tiers

Build an internal network for web, application and database servers. You
will test allowed paths and one path that should be blocked.

| From | To | Expected result |
|---|---|---|
| Web subnet | Web VM on TCP 443 | Connect |
| Web VM | Application VM on TCP 8443 | Connect |
| Application VM | Database VM on TCP 5432 | Connect |
| Web VM | Database VM on TCP 5432 | Block |

## 1. Prepare an isolated project

Allow for three billable VMs and their disks. Confirm you can create
`openstackPrivate` networks, routers, groups and enabled rules through the
Security Groups catalog workflow. Choose an image with offline boot,
console access, Python 3.7+ and netcat. The example disables the management
agent and requests no public IPs or external gateway.

Use Terraform 1.5 or later and [configure a token file](getting-started.md).
From the repository root, copy the [three-tier-application example](https://github.com/mahveotm/terraform-provider-mtncloud/tree/main/examples/three-tier-application)
into a new, private directory. Keep this directory and its state until cleanup.

```sh
umask 077
lab="$HOME/mtn-labs/three-tier-application"
mkdir -p "$HOME/mtn-labs"
mkdir "$lab" && cp examples/three-tier-application/main.tf "$lab/" && cd "$lab"
```

Stop if the directory already exists. Keep the version constraints in the example.

Check that the `demo-*` names and `10.42.10.0/24`, `10.42.20.0/24` and
`10.42.30.0/24` are free. To change the ranges, edit `local.tiers` in
`main.tf`. The gateway and rule sources follow the CIDRs. Check the
project default group before proceeding. It stays attached to every VM
and can grant wider access than the tier rules.

## 2. Plan and deploy

Save your own placement and sizing values in `terraform.tfvars`. Use
[network discovery](networking.md) to confirm the project and cloud.
Choose a [plan](../data-sources/plans.md) available for your instance type.

```hcl
group         = "MTNNG_CLOUD_AZ_1"
project       = "integration"
instance_type = "MTN-CS10"
plan_name     = "G2S4"
```

```sh
terraform init
terraform validate
terraform plan -out=network.plan
```

Expect **13 additions**. Each tier gets one network, security group,
ingress rule and VM. One router connects all three subnets. Stop if the
plan changes existing resources. Apply only after reviewing the plan.

```sh
terraform apply network.plan
terraform output tier_addresses
```

Record the `web`, `app` and `db` addresses. In MTN Cloud verify that each
VM has one private interface and the router has three internal subnets.
The VM uses a network ID, while the router uses the corresponding subnet ID.

## 3. Test the paths from the guests

On each disposable guest, open a console and run this temporary listener.
Set `IP` to that VM's private address and `PORT` to its port from the table.
The example below is for the database VM. Binding port 443 may require an
administrator on the web VM. Use an empty directory and serve no real data.

```sh
IP=10.42.30.12
PORT=5432
empty=$(mktemp -d)
python3 -m http.server "$PORT" --bind "$IP" --directory "$empty"
```

Keep the listeners running. From a second console on the **application VM**,
test the database first. Replace sample addresses with the recorded values.

```sh
nc -vz -w 5 10.42.30.12 5432
```

From the **web VM**, run both probes. The first should connect and the
second should fail. From another client on the web subnet, repeat the
first command with the web VM address and port 443 if a client is available.

```sh
nc -vz -w 5 10.42.20.12 8443
nc -vz -w 5 10.42.30.12 5432
```

If both database probes fail, check the listener, guest firewall, egress
rules and routing before drawing conclusions. If both succeed, review all
attached groups, including the default. A failed connection alone cannot
identify which control blocked it. These probes test TCP connectivity only.

## 4. Remove the lab

Stop each listener with Ctrl+C. Preserve any data you need. From the
Terraform directory, review the destruction plan for the 13 lab resources.

```sh
terraform plan -destroy -out=remove.plan
```

After confirming the targets, run `terraform apply remove.plan` and
`terraform state list`. Verify the VMs, disks, networks and router are gone
in MTN Cloud. If a network remains, check its router and VM attachments
before [retrying](recovery.md).

The [private load balancer tutorial](private-load-balancing.md) uses two
servers on **one** subnet. This lab places its VMs on separate subnets.
