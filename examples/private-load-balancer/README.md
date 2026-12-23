# Private web traffic across existing servers

[Follow the step-by-step tutorial](../../docs/guides/private-load-balancing.md) for setup, verification and cleanup.

Use Terraform 1.5 or later and [configure a token file](../../docs/guides/getting-started.md)
with permission to manage load balancers through `lboperate.terraform`. This example
creates a billable load balancer on an existing private network with one subnet.
It leaves the network, servers and firewall rules under their existing owners.

Choose two servers on that subnet that serve distinct responses on the same
port. Set `backend_port` to the service port. It defaults to 8080.
Allow the load balancer and its health checks to reach that port. A TCP check
only verifies that the port accepts connections. Check HTTP responses separately.

Replace the sample values in `terraform.tfvars` with your own.

```hcl
network_id   = 123
backend_port = 8080
backends = {
  web-a = "10.0.0.11"
  web-b = "10.0.0.12"
}
```

Run `terraform init`, `terraform validate` and `terraform plan`. With two
backends, expect six additions. Review them before running `terraform apply`.
The health check may warn while MTN starts probing members. After several
probe intervals run `terraform apply -refresh-only` and inspect
`terraform output backend_status`. If a member stays in `ERROR`, verify that
the service listens on its private address and that the firewall allows the
monitor to connect to the backend port. Provisioning can succeed even when
the health check fails.

From a host on the private network, set `VIP` to the address reported by
`terraform output -raw vip`. Open a fresh connection for each request.

```sh
for i in 1 2 3 4 5 6; do
  curl --fail --max-time 5 "http://${VIP}/"
done
```

Check for responses from both servers. To add capacity, add a new key to
`backends` and verify that the plan keeps the existing members and VIP.
Remove the stack with `terraform destroy` before retiring the backend servers.
