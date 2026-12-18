# Review VM network attachments

Use a read-only `MTN_CLOUD_TOKEN` and a provider build with
`mtncloud_instances` and `mtncloud_networks`. Run in a fresh directory with
its own state. Replace the sample group and project.

```sh
terraform init
terraform plan -var='group=MTNNG_CLOUD_AZ_1' -var='project=integration'
```

Read the proposed outputs without applying. Match each VM's network IDs to
the network list and check for unexpected secondary interfaces. Investigate
any `public_ip_reported = true`. A false result only means the API returned
no public address. Check routes, NAT and load balancers separately.
