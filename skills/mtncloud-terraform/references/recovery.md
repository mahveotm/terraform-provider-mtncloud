# Import and recovery

## A create timed out or failed

1. Check the workspace, provider alias, project and resource address. Use `terraform state list` and inspect the specific address locally with `terraform state show ADDRESS`. Avoid sharing state dumps.
2. Compare the recorded ID with MTN Cloud inventory in the same project. Use the console or, when available, the `mtncloud_instances` data source. Names alone can collide. An API timeout can leave a running operation.
3. If both sides have the same ID, inspect provisioning status and the next plan. A failed creation can leave a tracked resource marked for replacement. Resolve the underlying error and review data loss before retrying.
4. If only MTN has the VM, verify its identity and ownership, including whether another workspace manages it. Consider import before another create. If only Terraform has it, verify credentials, visibility and eventual consistency before concluding it was deleted.
5. If neither side has the object and no operation is pending, correct the inputs and re-plan. If the evidence conflicts, stop before another mutation and report what remains uncertain.

For a price-policy rejection, report the amount **over the limit** separately from the resource price. Check all sibling resources for partial success. Repeat the [pricing and allowance check](pricing.md) and resolve the rejection before retrying.

## A destroy timed out or failed

Check the resource ID, current status and MTN activity before retrying. A VM in `pendingRemoval` still exists. Keep it in state and leave its network in place until removal is confirmed. If MTN denies a confirmation read, check credentials and permissions.

With the provisioning retry fix, an explicit current-state refusal during VM provisioning triggers a wait and at most one further delete attempt within the original `timeouts.delete`. If removal has already started, the provider polls for completion. Check the installed version before relying on this behaviour.

## An uncertain peering order

Check **Catalog > Inventory** using the inventory ID in the diagnostic when available. An `ORDERED` item can still have a pending or failed workflow. Membership changes can span multiple orders. Check the execution status of each and refresh the plan before retrying.

If a group exists but is missing from state, confirm its design, hub and ownership before importing it. Import a full mesh by group name or a hub-and-spoke group as `name/hub_router_id`. Labels alone cannot identify the hub. During deletion, leave routers in place until the workflow succeeds and membership labels clear.

## Adopt an existing VM

Check import support in the installed version. Define the destination resource first. For authorized CLI import, use the numeric VM ID, for example `terraform import mtncloud_instance.web 123` with 123 replaced by the verified ID. Import writes state. Run a normal plan against the target workspace before applying anything.

For versions supporting the newer VM import behaviour, match the returned name, type code, plan name, group and project. Check read permissions for the project and security groups. A single custom group maps to `security_group`. With several, set `security_group = "default"` and list the custom names alphabetically in `security_groups`. If the API omits `create_user`, import assumes true. Observing an external IP does not confer management of it.

For adoption without changes, expect a plan with no changes. If it proposes replacement, identify the exact differing fields and compare them to remote observations and version-specific defaults. Avoid using state removal or broad `ignore_changes` to suppress unexplained differences. Report unresolved replacement risk before proceeding.
