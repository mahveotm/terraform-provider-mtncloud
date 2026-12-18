# Placing an instance

## Find compatible inputs

Use the branch supported by the installed schema.

| Need | Known object | List candidates when supported |
| --- | --- | --- |
| Site and project | `mtncloud_group` by name, then `mtncloud_resource_pool` by group and name | `mtncloud_projects` for the group |
| Sizing | `mtncloud_instance_type` by code and `mtncloud_service_plan` by group, type and name | `mtncloud_plans` for that type in the target project |
| Internal network | `mtncloud_network` by name and optionally cloud ID | `mtncloud_networks` in the target project |
| Public gateway | `mtncloud_external_network` by name and cloud ID | `mtncloud_external_networks` |

The plural project-scoped lookups in the [web template](../assets/web/main.tf) require a group with one cloud. Use the unique project code if names collide. For singular lookups, verify project membership separately. Older versions lack the service plan's `resource_pool` argument. Plan IDs can differ across projects even for the same plan name. Pass the name or code to the VM. Memory and root storage are in bytes. Divide by 1073741824 for GiB. Capacity alone gives no price information.

Use an exact match for known names. Treat zero results as missing and multiple results as ambiguous. Terraform's `one([])` returns null, so guard the count when a value is required. Check that the chosen network is active and belongs to the same group, cloud and project. For a managed network, use `tonumber(mtncloud_network.app.id)` as the VM's numeric `network_id`.

## Select by capacity

In the [web template](../assets/web/main.tf), supply either a fixed `plan_name` or a minimum such as `minimum = { vcpus = 4, memory_gib = 8 }`. Explain the ordering for “smallest”. The example minimizes vCPUs, then RAM, then root disk, using numeric ID to break ties. For “cheapest”, compare current project prices on the same billing basis. If rates are unavailable, report only capacity.

Plan `code` may be null. Use the unique project plan **name** for the VM and numeric ID for sorting. CPU, memory and storage may also be null. Guard comparisons and formatting with a filter such as `if try(..., false)`. Exclude unverified sizes and require positive whole GiB for root storage. Stop if nothing qualifies or the chosen name is ambiguous. Require exactly one matching network. Accept `ok` or `active` after trimming whitespace and ignoring case. Stop if the status is missing or unrecognized. The provider also rejects an explicitly inactive network during VM creation.

Dynamic selection runs again on refresh. New plans can change the selected size and cost, or trigger a blocked resize with data disks. Show the chosen plan during review. For stable sizing, switch to the approved fixed name and re-plan unless the user wants continuous reselection.

## Review connectivity

- For TCP ingress, set `destination_port_range` to the server port (for example, `"443"` for HTTPS). Leave `port_range` unset unless the client must use a specific **source** port. Omitting the destination can allow any destination port. Check the source CIDR and both port fields in the plan. In v0.3.0, setting a TCP or UDP destination port and omitting the source port gives `port_range = "1-65535"` in the plan. Keep intentional source port restrictions explicit, including on import. On older builds, set the numeric source range explicitly if the plan retains the old restriction.
- In v0.3.0, changing a security group rule replaces it. Review the replacement order and warn about possible loss of access if Terraform removes the old rule first, especially for SSH.
- The template provisions a VM and an HTTPS rule. It leaves web software, TLS certificates and public routing to separate configuration. Supply the intended IPv4 source CIDR. The VM takes a security group **name** and a rule takes its **ID**. The project's default group remains attached. Review inbound rules on **every** attached group, including the default, for broader CIDRs, port ranges, protocols and IPv6 access. The `mtncloud_security_group` lookup exposes metadata only. Check rules in the console or API if available. Report effective access as unverified when you cannot inspect them. Avoid changing a shared default group to narrow one VM's access.
- For private-only requests, omit public IP inputs and verify the network's automatic address assignment and actual VM addresses. An ingress rule alone cannot confirm reachability.
- For `mtncloud_router`, use `tonumber(data.mtncloud_external_network.public.id)` for `external_network_id`. Use internal **subnet IDs** for `internal_subnet_ids`. Passing the entire network's `subnet_ids` attaches every subnet.
- When available, `mtncloud_network_peering` includes all internal networks of each participating router. For `hub_and_spoke`, the hub must be a member. Network labels reveal membership but cannot verify the hub or design.
- A managed `floating_ip_pool` needs a single server, external routing and `wait_for_ready = true`. It conflicts with `os_external_network_id`. Removing the pool detaches the address from the VM. Check whether it remains allocated to the project. To switch pools, apply the detachment first, then configure the new pool.

## Review VM lifecycle

On versions with explicit placement, changing the primary network replaces the VM. When `install_agent` is supported, automatic detection considers the primary network's router connectivity at creation. Changing this setting explicitly can replace the VM. This option controls the guest management software.

Choose secondary interfaces and data disks at creation. Check disk backups before replacement or destruction. A guard against replacement with data disks does not prevent explicit destruction. With power management available, `power_state` requires waiting for readiness. Omitting it leaves power unmanaged. If suspension fails, verify actual status before considering a stop, which has different consequences.
