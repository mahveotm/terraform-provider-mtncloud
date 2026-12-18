---
page_title: "Self-managed Kubernetes"
description: "Order a private cluster and inspect nodes, access and upgrades."
---

# Self-managed Kubernetes

Use `mtncloud_catalog_options` with item code `K8S` to check `master_plan`,
`worker_plan` and `cni_provider` for your project. The control plane needs
at least G2S2. Use one control-plane node and zero workers for single-node
mode, or three control-plane nodes with workers and a reserved
`api_virtual_ip` for HA. All nodes use the selected network and security
groups. The order does not request public IPs. MTN chooses the initial version.

Keep the inventory receipt. A successful workflow alone does not confirm
cluster delivery. Check `mtncloud_kubernetes_clusters` and inspect the exact
cluster ID with `mtncloud_kubernetes_cluster`. Verify workload readiness
separately. To register workers in an existing load balancer pool, set
`target = "cluster:${data.mtncloud_kubernetes_cluster.web.id}:kube-worker"`
on `mtncloud_load_balancer_member_group`.

## Access and maintenance

```terraform
data "mtncloud_kubernetes_cluster" "web" {
  id              = 123
  include_updates = true
}

ephemeral "mtncloud_kubeconfig" "web" {
  cluster_id   = data.mtncloud_kubernetes_cluster.web.id
  cluster_uuid = data.mtncloud_kubernetes_cluster.web.uuid
}
```

Use Terraform 1.10+ for ephemeral access. MTN must supply an unmasked
kubeconfig over verified HTTPS. Use the sensitive `config` value only
with trusted ephemeral consumers. Do not log it or write it to disk.

For Terraform 1.14+, use a separate maintenance configuration. Pin the
UUID and version after reviewing the cluster. Check backups and disruption
budgets before invoking an upgrade. Review costs and workload capacity
before enabling or changing autoscaling.

```terraform
action "mtncloud_kubernetes_change" "workers" {
  config {
    cluster_id      = 123
    cluster_uuid    = "verified-uuid"
    current_version = "1.30"
    worker_group    = "workers"
    min_workers     = 2
    max_workers     = 5
    confirm         = "SCALE 123/2/5"
  }
}
```

Run `terraform apply -invoke=action.mtncloud_kubernetes_change.workers`.
Scaling requires an exposed autoscaler group inventory. For upgrades,
replace the three worker settings with an offered `update_id` and
`target_version` and set `confirm` to `UPGRADE 123/1.31` for target 1.31.
Verify completion in MTN before repeating any command. Order inputs remain
immutable. Changed node counts can cause the original order to report
unverified delivery. Forgetting a receipt leaves infrastructure billable.

The live pilot verified planning, rejected provisioning and receipt import.
Successful cluster delivery and maintenance were tested against a simulated API.
