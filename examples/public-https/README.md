# Public HTTPS passthrough

Choose a private network with one subnet, a routed external gateway and two
existing servers that serve the same TLS hostname. Permit port 443 from the
load balancer to the servers. Check pricing and access controls before apply.
The example allocates a public address. Destroy releases it.

Supply the network ID, the external pool name and a map of backend names to
private addresses. Run the following before DNS cutover with your own hostname
and health path. Verify that both servers handle traffic in their access logs.

```sh
address=$(terraform output -raw public_address)
curl --fail --resolve "app.example.org:443:$address" https://app.example.org/health
```

For termination use an HTTP pool and a TERMINATED_HTTPS listener with a
TLS container reference from MTN. The numeric certificate inventory ID
does not identify a listener container. Check certificate expiration and
the served chain independently. If MTN does not expose a SHA-256 fingerprint,
rotate by creating a separately named certificate, switching the listener
and verifying traffic before retiring the original.
