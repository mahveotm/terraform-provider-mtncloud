---
page_title: "Self-managed Kubernetes"
description: "Order a private cluster and inspect nodes, access and upgrades."
---

# Self-managed Kubernetes

The [self-managed Kubernetes order](../resources/kubernetes_order.md) is
a billable preview. Confirm pricing, quota and a cleanup procedure before
ordering. Terraform tracks the receipt and checks delivery. Releasing the
receipt leaves the cluster running and billable. [MTN Container Engine](../resources/container_engine_order.md)
uses a separate workflow with different inputs and receipt checks.

Use [catalog options](../data-sources/catalog_options.md) with item code
`K8S` to check `master_plan`, `worker_plan` and `cni_provider` for your
project. The control plane needs at least G2S2. All nodes use the selected
network and security groups. The order requests no public IPs. MTN chooses
the initial version.

| Topology | `control_plane_count` | `worker_count` | Other settings |
|---|---|---|---|
| Single node | 1 | 0 | Omit worker sizing and `api_virtual_ip`. |
| One control-plane node with workers | 1 | 1 or more | Omit `api_virtual_ip`. |
| High availability | 3 | 1 or more | Set `api_virtual_ip` to a reserved IPv4 address in the selected subnet. |

Keep the inventory receipt. A successful workflow alone does not confirm
cluster delivery. Check `mtncloud_kubernetes_clusters` and inspect the exact
cluster ID with `mtncloud_kubernetes_cluster`. Verify workload readiness
separately. To register workers in an existing load balancer pool, set
`target = "cluster:${data.mtncloud_kubernetes_cluster.web.id}:kube-worker"`
on `mtncloud_load_balancer_member_group`.

## Order identity and drift

Terraform keeps the first execution ID, linked cluster ID and UUID. It records
`initial_node_roles` only after verifying the requested topology, cluster site
and cloud, and every server's project and single network interface. Imports
and older state may lack a baseline. Confirm the original inputs, apply the
adoption plan if necessary, then refresh. The first verified snapshot cannot
establish earlier membership.

- `running` confirms infrastructure placement and the recorded topology.
- `scaled` means only workers were added or removed within the reported
  bounds of one enabled autoscaler group. Check the activity log for the cause.
- `drifted` flags unexpected membership, roles or counts.
- `unverified` includes missing server access, inconsistent placement or a
  changed execution or cluster link. The previous evidence remains in state.
- `pending` indicates an incomplete workflow. Wait for a final result.
- `failed` indicates a workflow or cluster failure. Check for partial
  resources before retrying.

The original node map stays fixed across refreshes. Compare it with the
current `node_roles` from `mtncloud_kubernetes_cluster` before maintenance.

## Access and maintenance

Use Terraform 1.10 or later for [ephemeral access](../ephemeral-resources/kubeconfig.md).
Verify the cluster ID in MTN Cloud before substituting it below.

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

MTN must supply an unmasked
kubeconfig over verified HTTPS. Use the sensitive `config` value only
with trusted ephemeral consumers. Do not log it or write it to disk.

Use Terraform 1.14 or later and a separate configuration for maintenance.
MTN must report a healthy, managed cluster. Pin its ID, UUID and current
version after reviewing the cluster. Check backups and disruption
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
Scaling requires a visible autoscaler inventory with at most one group.
Match the existing group's name if present. Choose a positive minimum and
a maximum at least as large. For upgrades, replace the three worker settings
with an `update_id` and `target_version` pair from `available_updates`
and set `confirm` to `UPGRADE 123/1.31` for cluster 123 and target 1.31.
The action skips an already satisfied request. It submits at most once per
invocation and waits up to 30 minutes for the same healthy managed cluster
to report the target version or enabled autoscaler bounds. Check workloads
separately. After a timeout or ambiguous response, review MTN activity and
refresh before invoking the action again. Coordinate independent runners.
Maintenance leaves the original order inputs unchanged.

The live pilot verified planning, rejected provisioning and receipt import.
Successful cluster delivery and maintenance were tested against a simulated API.
