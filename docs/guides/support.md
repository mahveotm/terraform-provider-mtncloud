---
page_title: "Lifecycle and verification matrix"
description: "Understand deletion authority and verification limits."
---

# Lifecycle and verification matrix

53 of 55 resources document import. Load balancer floating IP allocations
and backend member groups require creation through this provider. Read the individual schema for
replacement rules. The observations below describe release testing in one
tenant and may differ with other permissions or service plans.

| Resource family | Terraform ownership | Evidence and limits |
|---|---|---|
| MTN Object Storage | Direct buckets and dedicated object keys | Public lifecycle and import verified. Private endpoint requires internal DNS and routing. Reserve each managed key for a single writer. |
| Kubernetes | Protected order, cluster reads, ephemeral access and explicit maintenance | Live plans and failed receipt import verified. Price policy blocked delivery. Cluster access and changes simulated. |
| Database service | Read-only private member and snapshot inventory | Failed delivery checked live. Successful discovery simulated. Requires matching server and network details on single-interface VMs. Verify login and backup consistency separately. |
| Backup jobs | Schedule and retention | Live create, update, empty scheduled job warning, import and delete verified. Assign sources separately. |
| VM snapshots | Recovery point and explicit restore action | Inventory and unsupported OpenStack snapshot refusal checked live. Successful creation and rollback submission simulated. |
| Block storage | Independent disk and HVM attachment | Discovery checked live. Write lifecycle simulated. Requires eligible storage servers. |
| Instance | VM and attached infrastructure | Created and removed a disposable VM. Back up data before replacement. |
| Instance settings | Selected settings only | Adoption, description, restart, clean plan and release checked live. Review disk growth, plan, group and IP operations before using them. |
| Network | Private network | Disposable network created and removed. Remove dependants first. |
| Private load balancer | Separate parent and component resources | Parent discovery checked live. Verify backend traffic separately. |
| MySQL and Boost Cache | Protected order with optional confirmed VM deletion | Failed receipts checked live. Successful delivery and removal tested with a simulated API. |
| PostgreSQL, MariaDB and MongoDB | Protected order with optional confirmed standalone VM deletion | Verify database access separately. MongoDB planning checked live. |
| Managed MySQL and PostgreSQL | Application receipt and membership checks | Plans checked live. Delivery simulated. Forgetting leaves the application billable. |
| Public load balancing | Allocated IP, listener and policies | Live public IP, HTTPS passthrough configuration and HTTP redirect checked. Certificate upload blocked by the gateway. TLS termination tested locally. |
| Backend groups | Instance or cluster role in one pool | Cluster membership tested with a simulated API. |
| Environment, task, workflow and security group | Managed object | Representative imports verified against live IDs. |
| Credentials, key pairs and Cypher | Managed secret or key | Sensitive inputs may be absent on import. Review replacement and state exposure. |

For current implementation evidence, see the repository tests and the
[release history](https://github.com/mahveotm/terraform-provider-mtncloud/releases).
