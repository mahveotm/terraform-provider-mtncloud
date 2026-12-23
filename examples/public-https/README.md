# Public HTTPS passthrough

This example creates a billable load balancer and allocates a public IP.
The listener forwards TLS connections to existing servers on port 443.
Each server must present a valid certificate for the same hostname.

Use Terraform 1.5 or later. [Configure a token](../../docs/guides/getting-started.md)
with permission to inspect routers, run `lboperate.terraform` and allocate
a public address.

Choose a private network with one subnet, an external gateway connected to
the selected pool and two servers on that subnet. Verify both endpoints
privately, permit the load balancer to reach them and review external
access controls before deployment.

## Plan and deploy

Copy [main.tf](main.tf) to an empty directory. Save these inputs as
`terraform.tfvars` there, replacing the sample values. Select a unique
[external pool name](../../docs/data-sources/load_balancer_floating_ip_pools.md).

```hcl
network_id = 123
pool_name  = "public-network-01"
backends = {
  web-a = "10.0.0.11"
  web-b = "10.0.0.12"
}
```

Run `terraform init`, `terraform validate` and `terraform plan`. Expect one
load balancer, one pool, one member per backend, one listener and one
floating IP. Check costs and the selected network before running
`terraform apply`. The service can receive public traffic as soon as
the address is attached.

## Verify and clean up

Before changing DNS, replace the hostname and health path below. Open
several new connections and verify traffic on both servers in their access
logs. This example creates no health monitor.

```sh
address=$(terraform output -raw public_address)
for i in 1 2 3 4; do
  curl --fail --max-time 10 --resolve "app.example.org:443:$address" https://app.example.org/health
done
```

To terminate TLS on the [listener](../../docs/resources/load_balancer_listener.md)
instead, use an HTTP pool and a `TERMINATED_HTTPS` listener with a TLS
container reference from MTN Cloud. A numeric certificate inventory ID
cannot serve as that reference. Check certificate expiry and the served
chain independently.

Remove any DNS records pointing at the address and drain traffic before
running `terraform destroy`. Confirm MTN Cloud released the address and
removed the load balancer. The network, router and servers remain.
