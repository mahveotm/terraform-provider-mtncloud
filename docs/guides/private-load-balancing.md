---
page_title: "Tutorial - Balance HTTP traffic on a private network"
description: "Route requests to two servers, test a backend outage and remove the load balancer."
---

# Balance HTTP traffic on a private network

Create a private virtual IP (VIP) that accepts TCP connections on port 80.
A round-robin pool forwards each connection to one of two HTTP servers.
You will check both the health monitor and the responses clients receive.

## 1. Prepare two test backends

Use an existing private network with one subnet, two disposable Linux
servers on that subnet and a client with a route to the VIP. Check pricing
and quota for a load balancer and permission to run `lboperate.terraform`.
Allow the load balancer and its probes to reach the backend port. Restrict
access to the test network. Terraform leaves the servers, network and
firewall rules under their current owners.

On each server run the following in a private console with Python 3.7+.
Use `web-a` on the first server and `web-b` on the second. Set each
server's own address. Keep the process running during the test.

```sh
name=web-a
ip=10.0.0.11
site=$(mktemp -d)
printf '%s\n' "$name" > "$site/index.html"
python3 -m http.server 8080 --bind "$ip" --directory "$site"
```

## 2. Create the listener and pool

Use Terraform 1.5 or later and [configure a token file](getting-started.md).
From the repository root, copy the [private-load-balancer example](https://github.com/mahveotm/terraform-provider-mtncloud/tree/main/examples/private-load-balancer)
into a new, private directory. Keep this directory and its state until cleanup.

```sh
umask 077
lab="$HOME/mtn-labs/private-load-balancer"
mkdir -p "$HOME/mtn-labs"
mkdir "$lab" && cp examples/private-load-balancer/main.tf "$lab/" && cd "$lab"
```

Stop if the directory already exists. To reproduce the v0.6.4 configuration,
add `version = "= 0.6.4"` below `source` in the copied provider requirement.

Save `terraform.tfvars` with the actual numeric network ID and private
addresses. Keep the backend keys stable because Terraform tracks members
by those keys.

```hcl
network_id   = 123
backend_port = 8080
backends = {
  web-a = "10.0.0.11"
  web-b = "10.0.0.12"
}
```

```sh
terraform init
terraform validate
terraform plan -out=lb.plan
```

Expect **six additions**. Check the load balancer, TCP pool, two members,
health monitor and listener. Stop if the plan changes existing infrastructure.
After review, apply and record the private VIP.

```sh
terraform apply lb.plan
terraform output -raw vip
```

If creation times out, check MTN activity and [reconcile the request](recovery.md)
before retrying. A second request could create another billable service.

## 3. Verify traffic and recovery

Wait several six-second probe intervals. Review the refresh before
confirming it. The health check can warn without failing an apply.

```sh
terraform apply -refresh-only
terraform output backend_status
```

Expect `ONLINE` for both members. If either stays unhealthy, verify its
private address, listening port and firewall rules. On the **private client**,
replace the example VIP with the recorded address and run separate requests.

```sh
VIP=10.0.0.50
for i in 1 2 3 4 5 6; do
  curl --fail --silent --show-error --max-time 5 "http://$VIP/"
done
```

Look for both server names. A TCP monitor can pass even if HTTP returns
an error. If the responses are identical, check each server's index file.

On the disposable **web-a** server only, stop the test process with Ctrl+C.
Wait for the monitor to detect the outage. Refresh again and repeat the
requests. Expect only `web-b` after convergence. Restart the Python command
in the same web-a shell and confirm both servers return to rotation.
Record any failed requests during the transition. See [live test limits](support.md#resource-lifecycle-and-limits)
before using this exercise to assess availability.

## 4. Remove the load balancer

From the Terraform directory run `terraform plan -destroy -out=remove.plan`.
Confirm only the six lab objects are listed, then run `terraform apply remove.plan`.
Check the VIP is released and `terraform state list` is empty. Stop both
temporary servers, remove their test files and reverse any temporary firewall
changes. The original VMs and network remain and can incur charges.
