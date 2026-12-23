# Placing an instance

## Find compatible inputs

Confirm these lookups in the installed schema.

| Need | Known object | List candidates when supported |
| --- | --- | --- |
| Site and project | `mtncloud_group` by name, then `mtncloud_resource_pool` by group and name | `mtncloud_projects` for the group |
| Sizing | `mtncloud_instance_type` by code and `mtncloud_service_plan` by group, type and name | `mtncloud_plans` for that type in the target project |
| Internal network | `mtncloud_network` by name, `cloud_id` and `resource_pool_id` | `mtncloud_networks` in the target project |
| Public gateway | `mtncloud_external_network` by name and cloud ID | `mtncloud_external_networks` |

The [web template](../assets/web/main.tf) assumes a group with one cloud. Use the unique project code if names collide. Set the target project when looking up service plans. IDs can differ across projects even for the same plan name. Pass the name or code to the VM. Memory and root storage are in bytes. Divide by 1073741824 for GiB. Capacity alone gives no price information.

Use an exact match for known names. Treat zero results as missing and multiple results as ambiguous. Terraform's `one([])` returns null, so guard the count when a value is required. Check that the chosen network is active and belongs to the same group, cloud and project. For a managed network, use `tonumber(mtncloud_network.app.id)` as the VM's numeric `network_id`.

## Select by capacity

In the [web template](../assets/web/main.tf), supply either a fixed `plan_name` or a minimum such as `minimum = { vcpus = 4, memory_gib = 8 }`. Explain the ordering for “smallest”. The example minimizes vCPUs, then RAM, then root disk, using numeric ID to break ties. For “cheapest”, compare current project prices on the same billing basis. If rates are unavailable, report only capacity.

Plan `code` may be null. Use the unique project plan **name** for the VM and numeric ID for sorting. CPU, memory and storage may also be null. Guard comparisons and formatting with a filter such as `if try(..., false)`. Exclude unverified sizes and require positive whole GiB for root storage. Stop if nothing qualifies or the chosen name is ambiguous. Require exactly one matching network. Accept `ok` or `active` after trimming whitespace and ignoring case. Stop if the status is missing or unrecognized. The provider also rejects an explicitly inactive network during VM creation.

Dynamic selection runs again on refresh. New plans can change the selected size and cost, or trigger a blocked resize with data disks. Show the chosen plan during review. For stable sizing, switch to the approved fixed name and re-plan unless the user wants continuous reselection.

## Review connectivity

- Enabled rules require `policy = "accept"` and an explicit remote CIDR or security group UUID. For TCP and UDP set `destination_port_range` to a port or ascending range within 1–65535. Omit `port_range` and `priority`. Terraform plans unrestricted source ports. For ICMP omit both port ranges.
- Changing a rule replaces it. Check the replacement order for interruptions, especially for SSH. Stop if a replacement would widen a legacy source port restriction.
- The web template provisions a VM and allows TCP 443 from the supplied IPv4 CIDR. Configure web software, TLS certificates and public routing separately. The VM takes a security group name and a rule takes its ID.
- Review every attached group, including the project default. Where supported, use `mtncloud_instance_exposure` with explicit ingress and egress allowlists. Require `complete` and an empty `violations` list. Check permitted and denied traffic separately. Avoid changing a shared default group to narrow one VM's access.
- For private-only requests, omit public IP inputs and verify the network's automatic address assignment and actual VM addresses. An ingress rule alone cannot confirm reachability.
- For `mtncloud_router`, use `tonumber(data.mtncloud_external_network.public.id)` for `external_network_id`. Use internal **subnet IDs** for `internal_subnet_ids`. Passing the entire network's `subnet_ids` attaches every subnet.
- When available, `mtncloud_network_peering` includes all internal networks of each participating router. For `hub_and_spoke`, the hub must be a member. Network labels reveal membership but cannot verify the hub or design.
- A managed `floating_ip_pool` needs a single server, external routing and `wait_for_ready = true`. It conflicts with `os_external_network_id`. Removing the pool detaches the address from the VM. Check whether it remains allocated to the project. To switch pools, apply the detachment first, then configure the new pool.

## Review VM lifecycle

New VMs require `network_id`. Changing the primary network replaces the VM. If you omit `install_agent`, the provider checks the primary network's router connectivity at creation. Changing this setting explicitly can replace the VM.

For `mtncloud_instance`, add secondary interfaces and data disks at creation or append them to a running single-server VM. Retain existing entries when editing either set. A guard against replacement with data disks does not prevent explicit destruction. Verify backups first.

Setting `power_state` requires `wait_for_ready = true`. Omitting it leaves power unmanaged. If suspension fails, verify the actual status before considering a stop.
