# Changelog

All notable changes to this provider are documented here.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.7.0] - 2026-12-23

Read the [upgrade guide](docs/guides/upgrading.md) before changing existing
workspaces. The constraint `~> 0.6.5` excludes v0.7.0. Review the first plan
with the new version before enabling spending controls.

### Added

- Verify snapshot and release archives with the
  [package checker](contributing/releasing.md#rehearse-the-package-layout).
  Check platform coverage, checksums, binary names and execute permissions.
- Document [support levels](docs/guides/support.md#support-levels),
  rollout and upgrade checks, [troubleshooting](SUPPORT.md) and
  [security reporting](SECURITY.md). CI now summarizes local statement
  coverage and counts files with no covered statements.
- Check a saved plan for destroy-first replacements with the optional
  [replacement check](docs/guides/billing.md#check-replacement-order-before-applying-a-saved-plan)
  before applying it in a deployment pipeline.
- Review tenant charges with `mtncloud_billing_summary`, filter invoice
  history with `mtncloud_invoices` and inspect individual instance or
  server invoices with `mtncloud_resource_costs`. All three expose
  `running_price` separately from `total_price`. The optional provider
  setting [`monthly_spending_limit`](docs/guides/billing.md) blocks
  covered creates when the account `total_price` reaches the threshold
  or when current charges cannot be verified. Amounts can be estimates.

### Changed

- Publish reference pages for the snapshot and Kubernetes actions. Validate
  Registry snippets and check documentation links and provider constraints in CI.
- Update the [load balancer drill](docs/guides/private-load-balancing.md)
  to check HTTP status and response bodies continuously. Live probes
  detected request timeouts during both failover transitions.
- Publish a [lifecycle audit](contributing/lifecycle-audit.md) of managed
  resources and distinguish live checks, simulations and remaining limits
  in the [verification matrix](docs/guides/support.md).

### Fixed

- Stop plans that add `create_backup`, `shutdown_days` or `expire_days`
  to an existing VM when the corresponding value is absent from state.
  Even `create_backup = false` could replace an imported VM. Omit
  unrecorded arguments when [adopting a VM](docs/resources/instance.md#import).
- Require an explicit inventory result during name lookups and cleanup.
  Report recovery steps for uncertain creates and retain the returned
  ID in diagnostics when the rest of the object cannot be decoded.
- Wait for a confirming read after monitoring group deletion before
  removing the group from state.
- Recheck backup job ownership and source assignments before each delete
  attempt. Recheck the identity, size and attachment state of a block
  volume before retrying deletion. Stop automatic replay of router
  deletion, volume resize and attachment changes, and snapshot operations.
- Require a missing-key response from S3 before treating an object in an
  owned bucket as absent. A gateway 404 now stops the operation.
- Verify the current VM server and address before each floating IP
  attachment or detachment attempt. Stop if either changed while waiting
  for a retry or refreshing the session.
- Restore VM shutdown and expiry intervals during import. Preserve the
  project code when it matches the provider default and stop a replacement
  caused solely by switching between equivalent project names and codes.
  For an existing VM or network in the same group, require a known
  project before planning a project change.
- Accept an optional `ID/FQDN` import hint when MTN omits the network
  domain name. A nonempty name returned by MTN takes precedence.
- Require exact, unique storage bucket matches, verify returned object
  IDs and restore archive storage provider names during import.
- Record each archive bucket's backing registration ID. Block refresh,
  updates and deletion if the observed ID differs, including when applying
  saved update or destroy plans.
- Preserve empty descriptions for archive buckets and security groups.
  Reject project-only security group placement before creation.
- Report pending rule synchronization through `cloud_synced` and improve
  timeout diagnostics for VM agent registration and deletion. Retry
  transient status reads without replaying uncertain writes.
- Validate the format of spending limit amounts and currencies during
  Terraform configuration validation.

## [0.6.5] - 2026-12-19

### Added

- Publish deployment tutorials and service-specific references. Include
  optional HCL review instructions for editors that support project skills.
- Add optional `recovery_protection` to `mtncloud_instance`. Verify signed
  evidence and current recovery status before deleting or replacing a
  protected VM. Changes to the policy must pass its previous checks.

- Select compute, monitoring, security, automation and networking checks
  independently or run them together with `make acceptance-full`.
  The [acceptance runner](contributing/acceptance-testing.md) reports
  progress as JSON Lines and verifies deletion by ID. Writes beyond
  monitoring require explicit opt-in.
- Add an [upgrade guide](docs/guides/upgrading.md) for v0.6.4 users.
  Compatibility checks now cover ephemeral resources, actions, sensitive
  attributes and storage registration migration to write-only keys.
- Add six [deployment review examples](README.md#deployment-reviews)
  for tenant approvals, credential rotation, privileged access, VM
  exposure, recovery objectives and combined production readiness.
- Warn when the price of a new catalog order is unknown. Set
  `require_verified_catalog_price = true` to block purchases through all
  ten order resources while verified quotes are unavailable. Existing
  receipts remain readable and importable. Price policy errors report
  recognized overages without exposing submitted credentials.
- Run `make catalog-check` to verify all ten catalog forms using HTTPS GET
  requests without creating a monitoring group. Manual acceptance runs
  in GitHub Actions now default to this read-only check.
- Document [NFS and SMB discovery](docs/guides/file-storage.md), including
  quota defaults, client access options and SMB password rotation risks.
  MTN allows all client IPs when the list is empty. Share creation,
  updates and deletion remain unsupported.
- Run a synthetic PostgreSQL application restore with the standalone
  `mtncloud-recovery-verifier` CLI. Verify a private target and sign the
  backup and drill records consumed by `mtncloud_recovery_readiness`.
  Existing configurations and VM lifecycle behavior are unchanged.
- Track the first observed workflow execution, cluster UUID and verified
  server roles for self-managed Kubernetes orders. Report worker changes
  consistent with autoscaler bounds separately from unexpected membership
  changes. Preserve the original evidence when placement cannot be verified.
- Add `mtncloud_container_engine_order` as an order-only preview for MTN
  Container Engine (`mks`). Validate control-plane layout, Kubernetes
  version, worker sizing, network ranges and optional autoscaling against
  the project and catalog. Track and import the order receipt, including
  failed orders. The live pilot confirmed failure reporting and import
  after a price policy rejection. Cluster readiness and authenticated
  access remain unverified. Forgetting a receipt leaves any provisioned
  infrastructure and charges in place.

- Check a VM's recovery objectives with `mtncloud_recovery_readiness`.
  Verify signed external recovery points and restore drills against live
  VM and disk inventory. This opt-in review makes no changes to VM deletion.
- Review a VM's visible addresses, firewall and security group rules with
  `mtncloud_instance_exposure`. Include the project default in flow checks.
- Detect conflicting roles and effective feature grants across visible
  tenant users with `mtncloud_access_review`.
- Reconcile visible MTN activity with approved event IDs using
  `mtncloud_privileged_activity`. MTN does not report historical privileges.
- Pass user passwords, SSH private keys and passphrases, task passwords
  and storage registration keys through versioned write-only arguments
  with Terraform 1.11+. Use ephemeral inputs to keep values out of saved
  plans. Increase each configured version on updates. Changing a key
  pair version replaces the key pair.
- Inspect assigned backup sources with `mtncloud_backup_job.backup_ids`.
  Scheduled jobs with no assigned sources now produce a warning.

### Changed

- Reorganize the [contributor guides](CONTRIBUTING.md) and move live test
  instructions to [Acceptance testing](contributing/acceptance-testing.md).
  The [verification matrix](docs/guides/support.md) now distinguishes the
  automated check from separate live exercises, simulations and unverified
  behavior.

### Fixed

- Check for already satisfied Kubernetes upgrades and autoscaler changes.
  Submit each change at most once per invocation and wait up to 30 minutes
  for the same healthy cluster to report the requested settings. Check MTN
  activity before retrying an interrupted operation.

- Keep returned storage access keys out of imported and write-only state.
  Protect historical state and rotate credentials when migrating.
- Serialize snapshot operations per VM and check for outstanding restores
  before creation. Report unsupported snapshot types and missing eligible
  block storage servers.
- Retain managed firewall rules during empty or console-only inventory
  refreshes. Report conflicting settings when MTN synchronizes a rule.
- Preserve HTTP 429 on HTML gateway responses so status pollers can wait
  without replaying a provisioning request.

## [0.6.4] - 2026-12-19

### Added

- Verify signed storage owner discovery with `mtncloud_mos_access`.
  Pin an HTTPS endpoint and use a matching Cypher credential group or
  supply the access and secret keys through the runner environment.
- Create and import `mtncloud_mos_bucket` resources. Require ownership
  and an empty bucket for deletion. Wait for inventory to converge.
- Manage and import dedicated files up to 16 MiB with `mtncloud_mos_object`.
  Verify SHA-256 on upload and refresh. Stop on external changes and require
  explicit exclusive writer confirmation for content updates and deletion.
- Add `mtncloud_rabbitmq_order` and `mtncloud_kafka_order` as billable,
  order-only previews. Both validate catalog choices and placement, support
  write-only administrator passwords and import by inventory item ID.
  Terraform tracks the receipt only. Forgetting it leaves the service running
  and billable.
- Check that RabbitMQ is locked to one node. Kafka requires an explicit
  security group and at least 100 GB of root storage. MTN adds a separate
  60 GB data disk.

A live RabbitMQ pilot confirmed failed receipt import and refresh after a
price-policy rejection. Successful provisioning, authenticated connectivity
and infrastructure removal remain unverified for both previews.

### Verification

- Verified public MOS access, creation, import, update, drift protection,
  non-empty bucket refusal and cleanup live. The private endpoint requires
  internal DNS and remains unverified. The tested gateway accepted stale
  If-Match headers. Serialize all writes to managed keys.

## [0.6.3] - 2026-12-19

### Added

- Order single-node and highly available Kubernetes clusters with
  `mtncloud_kubernetes_order`. Inspect clusters and node roles with
  `mtncloud_kubernetes_clusters` and `mtncloud_kubernetes_cluster`.
  Read ephemeral kubeconfig over verified HTTPS and explicitly invoke
  `mtncloud_kubernetes_change` for autoscaler changes or offered upgrades
  with Terraform 1.14 or later. Forgetting a receipt leaves the cluster running.
- Discover private database members with `mtncloud_database_service`.
  Pin the original execution, application and members, and optionally
  count available VM snapshots. Verify database login and recovery
  consistency separately.
- Opt in to tenant and principal checks at authentication and renewal.
  Pin a placement policy for instance, network and storage registration
  checks and review visible inventory with `mtncloud_placement_review`.
- Use ephemeral `mtncloud_cypher_secret` reads and versioned write-only
  arguments on `mtncloud_credential` with Terraform 1.11+. Existing sensitive
  arguments retain their state behavior.
- Configure UDP load balancer listeners and pools with `UDP-CONNECT`
  health monitors. A member can appear online when a firewall drops
  probes or ICMP replies. Verify packet delivery separately.

### Fixed

- Report the amount over the limit for recognized MTN price policy
  refusals during VM creation and omit raw validation fields.
- Retry throttled identity checks before using an initial or renewed token.
  Guarded requests wait one minute on HTTP 429 when MTN omits `Retry-After`.
- Reject IPv6 primary CIDRs and gateways when planning creation or
  replacement of an `openstackPrivate` network. MTN requires IPv4 for
  the primary subnet. Existing networks remain readable and removable.

## [0.6.2] - 2026-12-18

### Added

- Schedule backup jobs with `mtncloud_backup_job` and manage retention.
  Assign sources separately in MTN. Discover backup types, jobs, backups,
  results and restore activity through five new data sources.
- Discover and capture VM recovery points with `mtncloud_instance_snapshots`
  and `mtncloud_instance_snapshot`. The `mtncloud_restore_snapshot` action
  requires Terraform 1.14+, a stopped VM and explicit confirmation.
  Acknowledgement confirms submission only. Verify completion in MTN.
- Preview independent block volumes and HVM attachments with
  `mtncloud_volume` and `mtncloud_volume_attachment`. Detach before growth.
  Automatic replacement and shrinking are blocked. Apply the exact
  `delete_volume_id` separately to authorize permanent deletion.
- Discover storage servers and individual volumes. Volume inventory now
  reports size, type, boot disk status, resize capability and encryption
  when MTN provides them.

### Verification limits

- Live checks covered job scheduling, retention, import, removal, snapshot
  discovery and disk inventory. The tenant price policy prevented a
  dedicated snapshot VM, and no eligible block storage server was visible.
  Snapshot creation, rollback submission and successful independent
  volume writes were exercised with a simulated API.

## [0.6.1] - 2026-12-18

### Fixed

- Confirm the same active policy, settings and final position in the last
  listener snapshot before removing a Layer 7 policy.
- Reject duplicate member identities and stop refresh when a backend
  group no longer contains any previously tracked member. Inspect the
  pool manually if creation timed out before recording member IDs.
- Fix imports of the Managed Database and MongoDB catalog previews when
  MTN omits security groups or client prefixes. When product codes are
  unavailable, import requires a unique recognized name and a matching
  inventory product ID.
- Verify managed MySQL and PostgreSQL delivery against a single workflow
  execution. Preserve the original member IDs across refreshes, report
  unexpected members as drift and detect provisioning failures even when
  the workflow reports success. Forgetting the receipt leaves the
  application running and billable.
- Reject MongoDB form defaults that would add an unintended database
  or user. A live pilot confirmed that Terraform can import a failed
  receipt after a price-policy rejection. Successful delivery, authenticated
  connectivity and VM removal remain unverified in that pilot.

## [0.6.0] - 2026-12-18

### Added

- Allocate a routed public IP with `mtncloud_load_balancer_floating_ip`,
  discover eligible pools and configure HTTPS passthrough or termination.
  Termination requires an existing TLS container reference. Discover and
  manage SSL certificates with private key material supplied by the runner.
- Add `mtncloud_mongodb_order` with authentication, TLS and explicit client
  prefixes. Track managed MySQL and PostgreSQL applications and member
  identities with `mtncloud_managed_database_order`. Forgetting a managed
  application leaves the service running and billable.
- Append host and path rules with `mtncloud_load_balancer_l7_policy`.
  Reject requests or redirect to an HTTP pool or URL. Remove policies in
  reverse order. Listener deletion requires an empty policy inventory for
  HTTP and terminated HTTPS.
- Register an instance or cluster role with `mtncloud_load_balancer_member_group`.
  Review member IDs before removal. Group settings are replacement-only.
- Inspect applications with the read-only `mtncloud_apps` and
  `mtncloud_app` data sources. Look up an application by ID or a verified
  catalog workflow link, check member VM status and placement, and compare
  membership with `expected_instance_ids` to find added or missing VMs.
  Application discovery grants no deletion rights.
- PostgreSQL and MariaDB orders now support the same optional VM removal
  as MySQL and Boost Cache. Destroy remains blocked by default. Apply the
  verified original VM ID as `delete_instance_id` in a separate change
  before destroy. Removal can delete disks. MTN keeps the inventory receipt.
  Imported orders cannot authorize removal.
- Terraform 1.11 and later can supply creation passwords through the
  write-only `database_password_wo` and `admin_password_wo` arguments.
  Runner environment variables remain supported. Changing a password
  input does not rotate credentials.
- Discover cloud IDs with `mtncloud_groups`. Scope `mtncloud_security_groups`
  and `mtncloud_network_subnets` to a project by name, code or explicit
  provider opt-in. Read security group location UUIDs and subnet network
  IDs, DHCP settings and activation status.
- Manage ingress and egress using IPv4 or IPv6 CIDRs and same-project
  security group UUIDs. Use `mtncloud_security_group.external_id` for
  peer rules. TCP and UDP require a destination port or range. Omit both
  ports for ICMP and ICMPv6.
- Check ICMP reachability with `type = "PING"` on a load balancer health
  monitor. Use HTTP or TCP for application health.
- Define weekly VM power schedules with `mtncloud_power_schedule` and
  manage assignments with `mtncloud_instance_power_schedule`. Schedules
  start disabled. Import existing assignments before changing them.

### Fixed

- When MTN hides all product codes, standalone database and Boost Cache
  imports accept a unique recognized product name and require the receipt
  to match the product ID. New orders still require a product code.
- Prevent a workflow linked to an application from authorizing standalone
  removal of a member VM.

## [0.5.0] - 2026-12-18

### Upgrade notes

- Existing orders remain protected. Only newly verified MySQL and Boost
  Cache orders with a structured creation link support optional VM removal.
  Apply the exact original VM ID as `delete_instance_id` separately. Destroy
  then permanently removes the VM and can remove its disks. MTN keeps
  the inventory receipt. Imports never authorize VM removal.
- For existing VM settings, omit fields to relinquish control without
  undoing changes. Use an empty `floating_ip_pool` to explicitly release
  an address previously attached by this resource. Back up disks first.

### Added

- Pin verified creation IDs and expose `instance_id` on verified running
  catalog VMs. Check the workflow, placement and identity before removal.
- Extend `mtncloud_instance_settings` with plan changes, security groups,
  disk addition and growth, managed floating addresses, a restart trigger
  and a configurable timeout. Apply disruptive changes separately on a
  running single-server VM.
- Add 16 data sources covering groups, security groups, subnets, instance
  floating addresses, virtual images, datastores, storage volumes and types,
  private load balancers, key pairs, users, workflows and tasks. Add the
  provider project alias and optional cloud ID for scoped discovery.
- Document imports for all 38 resources and add five guides covering
  setup, imports, networking, lifecycle verification and recovery.
- Add `make acceptance` and a manual or opt-in scheduled live workflow
  for four catalog form checks and a disposable monitoring group.

- Preview standalone PostgreSQL and MariaDB orders with
  `mtncloud_postgresql_order` and `mtncloud_mariadb_order`. Choose a version
  and explicit client CIDRs. TLS is required by default. Supply database
  passwords through engine-specific environment variables.
  These billable, order-only previews track inventory receipts. Destroy
  requires `allow_forget` and only removes the receipt from Terraform state.
  Remove the service separately in MTN Cloud to stop charges.
- Boost Cache, MySQL, PostgreSQL and MariaDB orders now expose
  `provisioning_status` alongside MTN’s raw `execution_status`. A running VM
  confirms infrastructure delivery. Verify service connectivity separately.

### Fixed

- Detect provisioning rejections inside completed workflow events, even
  when MTN reports success. Creation requires a uniquely linked running VM.
  If verification fails, Terraform retains the receipt for recovery. Import
  and refresh warn about failed or unverified orders without resubmitting.

- New enabled `mtncloud_security_group_rule` resources use MTN’s Security
  Groups workflow and verify cloud inventory on creation and removal.
  Enabled rules require TCP or UDP ingress with an explicit source CIDR
  and destination port or range. Existing numeric rules stay in place.
  [Check enforcement before replacing them](docs/resources/security_group_rule.md#correcting-an-existing-rule).

## [0.4.0] - 2026-12-18

### Upgrade notes

- Network, group and security group name lookups now require a unique exact
  match across the returned pages. Incomplete inventory produces a diagnostic.
  Set `resource_pool_id` on network or security group lookups to select a
  project. Network lookups also accept `cloud_id`.
- Use the final console URL. The provider no longer follows redirects with
  authenticated requests. Markup responses cannot confirm a write or deletion.

### Added

- Configure `token_file` or `MTN_CLOUD_TOKEN_FILE` to read a bearer token
  from a regular file. Password and token-file authentication share one
  login per client and can renew once after a 401. Static tokens do not renew.
- Adopt selected VM metadata and power settings with `mtncloud_instance_settings`.
  Omitted settings stay unmanaged. Destroy leaves the VM in place. Do not
  manage the same VM with both this resource and `mtncloud_instance`.
- Append secondary interfaces and data disks to a running single-server
  instance. Existing attachment IDs must be verifiable. Removing disks,
  changing their size or detaching interfaces is unsupported. Apply plan
  changes separately. Explicit VM destruction can still delete data disks.
- Manage private load balancers, pools, listeners, members and health monitors.
  The private load balancer example requires one subnet and access to the
  public `lboperate.terraform` task. Check backend health separately.
- Preview billable Boost Cache and standalone MySQL catalog orders with
  `mtncloud_boost_cache_order` and `mtncloud_mysql_order`. Workflow success
  does not confirm service readiness. Destroy requires explicit opt-in and
  only forgets the order. Remove the service separately to stop charges.

### Changed

- Compare schemas with the latest stable release and check a VM state
  upgrade before publishing. Run the same verification workflow on tags
  and check release dependencies before importing the signing key.

## [0.3.1] - 2026-12-18

### Added

- Browse catalog products with `mtncloud_catalog_items`, inspect form
  inputs with `mtncloud_catalog_item`, and look up available choices with
  `mtncloud_catalog_options`. Choices can depend on the selected project
  and other non-secret form values.
- Read catalog inventory and workflow status with `mtncloud_catalog_orders`
  and `mtncloud_catalog_order`. These data sources do not submit orders
  or store task output.

### Changed

- Source builds now require Go 1.26.12 or later. Updated
  `golang.org/x/net` to v0.64.0 and added a vulnerability scan before
  release signing.
- Run `make examples` to validate standalone Terraform examples against
  a local provider build without accessing MTN Cloud.
- Network peering checks the current MTN catalog form during planning
  when router IDs are known and again before submitting each order.
  Hub choices are limited to the selected routers. The provider sends
  each order once and verifies router membership between batches.
- When Terraform saves an interrupted peering order in private state,
  refresh checks its status and router membership without resubmitting
  the order. If MTN returned no usable order ID, automatic retries are
  blocked. Check Catalog > Inventory before changing state.

### Fixed

- Keep a shared network domain in state when MTN returns HTTP 404 for
  its detail URL but still lists the same domain ID in inventory.
- Wait for peering labels to clear after the deletion workflow succeeds
  before Terraform proceeds with router removal.
- Fix a first-plan error in the shared services example on Terraform 1.5.7
  by checking the network ID and subnet count before router creation.

## [0.3.0] - 2026-12-18

### Upgrade notes

- **New instances require `network_id`.** Choose an active primary network
  in the target project, group and cloud. Changing the primary network
  replaces the VM. Review the first plan after upgrading, especially for
  imported VMs and networks.
- **Security group rule changes now replace the rule.** MTN rejected
  in-place edits during live testing. Terraform normally removes the old
  rule first, which can interrupt access. Review the replacement order
  and the project's default group before applying.
- For TCP and UDP rules with `destination_port_range` set, omitting
  `port_range` now sets the source range to `1-65535`. Keep intentional
  source restrictions explicit. For SSH, move the service port from
  `port_range` to `destination_port_range = "22"`.
- **Review router gateways and network labels.** Removing
  `external_network_id` detaches the gateway. Changing it can change the
  public IP. Network labels beginning with `pcx-group:` are reserved for
  peering and must be removed from user-managed label lists.

### Added

- Discover projects and instances by ID or exact name with
  `mtncloud_project` and `mtncloud_instance`. List inventory with
  `mtncloud_projects`, `mtncloud_plans`, `mtncloud_instances`,
  `mtncloud_networks` and `mtncloud_routers`, with optional `name_regex`
  filtering.
- Set `additional_network_ids` and `data_volumes` at instance creation.
  The provider rejects later changes to secondary interfaces and data
  disks. Import reads existing attachments, and omitting these settings
  preserves them. The provider blocks resizing and replacement when data
  disks are present. Explicit destruction can still delete disks.
- Manage instance power and floating IPs with `power_state` and
  `floating_ip_pool`. Both require `wait_for_ready = true`. Removing the
  power setting leaves the VM as it is. Removing the pool detaches the
  address from the VM. It may remain allocated to the project.
- Control guest agent installation with `install_agent`. By default the
  provider checks the primary network's router connectivity at creation.
  Changing `install_agent` replaces the VM.
  Inspect `agent_status`, `agent_source` and `agent_version` on refresh.
- Manage full mesh or hub-and-spoke peering with the
  `mtncloud_network_peering` resource. Update membership in place and
  inspect visible routers and networks with the matching data source.
  All internal networks on member routers participate. Changing the group
  name, topology or hub router replaces the peering group.
  Import a full mesh by group name or a hub-and-spoke group with
  `name/hub_router_id`.
- Added the `mtncloud-terraform` agent skill with web VM and monitoring
  templates. New examples cover inventory, temporary VMs, private APIs,
  three-tier networks, shared services, recovery drills, provisioning
  workflows and scheduled jobs.

### Changed

- The Terraform skill checks prices and remaining spending allowances before
  billable changes. It flags unverified costs when access is restricted and
  treats unresolved price-policy rejections as blockers. A configured budget
  alone does not establish available funding.
- The skill highlights possible access interruptions during firewall rule
  replacement and covers recovery after partial creation or interrupted
  deletion. Its web template accepts networks reporting `ok` or `active`.
- The automated provisioning and scheduled batch examples now load shell
  scripts from a pinned GitHub commit. This avoids sending inline shell
  commands through MTN's web application firewall. The task runner needs
  HTTPS access to `raw.githubusercontent.com`.
- Resolve instance service plans and security groups in the selected
  project. The `mtncloud_service_plan` data source accepts `resource_pool`.
  New root disks use the plan's storage size in whole GiB. Security group
  changes and supported service plan changes update the VM in place.
- Update router subnets, gateways and `enabled` in place and wait for
  readiness. The provider blocks router deletion while any attached
  internal network belongs to a peering group.
- Set `active` on security groups at creation or update. Omitting it
  activates new groups and preserves the observed setting on existing groups.
- When deleting an instance or network, wait for MTN to confirm removal
  with HTTP 404. If confirmation fails or times out, Terraform keeps the resource
  in state. Retrying while removal is pending resumes polling without
  sending another delete request.
- Resolve `floating_ip_pool` by name in the selected project and request
  the address during provisioning. Check the router gateway and confirm
  the assigned address before reporting success.
- Provisioning errors include the last observed status or failed process
  step when available. HTTP 403 diagnostics distinguish API denials from
  firewall blocks and omit raw denial bodies and query strings.

### Fixed

- When MTN refuses to delete a provisioning VM because of its current
  state, wait for provisioning to settle and retry once within the original
  `timeouts.delete`. If removal starts independently, only poll for completion.
- Restore usernames on import and refresh for username-based credentials.
  Keep secret fields in Terraform state when MTN omits them.
- Read monitoring alert targets returned as numeric IDs or objects, so a
  successful creation can be recorded in state in either case.
- Resolve nested tasks by eligible operational workflow ID or unique name.
  Send both the ID and name when creating or updating the task.
- Send `workflow_id` as the top-level `taskSetId` when creating an instance.
  Previously MTN could create the VM without running its provisioning tasks.
  Existing VMs do not rerun the workflow on refresh.
- Wait for MTN to publish a subnet ID when creating an `openstackPrivate`
  network with a CIDR. Keep the allocated network ID in state if the
  confirmation read fails or times out.
- Treat an HTTP 404 from the OAuth token endpoint as an authentication
  error. Only a 404 from the resource itself confirms its absence.
- Retain the instance ID if provisioning fails after allocation. Restore
  placement and settings when importing instances and networks. Verify
  instance metadata, security group membership and plan changes against MTN.
- Continue refreshing instances when access to optional guest agent
  details is restricted. Report `agent_status = "restricted"` in that case.
  Log heartbeat timestamps at debug level and keep them out of Terraform
  state so routine check-ins do not cause drift.
- Correct SSH and HTTPS examples to use the destination port.
- Decode boolean, numeric and string flags consistently. Reject unknown
  flag values and report failed operations even when MTN returns HTTP 200.
- Preserve router subnet IDs when MTN omits the interface CIDR and the
  attached network has a single subnet.
- Resume polling a VM already in `suspending` without issuing a second
  suspend request. Back off when MTN rate-limits status checks.

### Known limitations

- Attaching a floating IP to an existing VM can time out even when the
  router matches the pool. Prefer setting `floating_ip_pool` at creation.
- MTN can accept a suspend request and return the VM to `running`.
  The provider reports the unconfirmed change. Use `stopped` if the
  image does not support suspension.

## [0.2.16] - 2026-10-28

### Added

- `mtncloud_external_network` and `mtncloud_external_networks` for discovering
  router gateways by name or listing available names and IDs within a group,
  cloud, and resource pool. Group and pool can inherit provider defaults.

### Fixed

- Router examples now discover public gateways through MTN's external-network
  options instead of the tenant network endpoint, which may not expose them.

## [0.2.15] - 2026-10-27

### Changed

- Published from the same source commit as `0.2.14`; no source changes.

## [0.2.14] - 2026-10-27

### Added

- `subnet_ids` on the `mtncloud_network` data source for attaching existing network
  subnets to routers without hardcoding subnet IDs.
- `mtncloud_router` for MTN's neutronRouter offering, with typed resource-pool,
  internal-subnet, and external-network inputs, import, and create/delete readiness
  checks. Router configuration changes require replacement. The REST create request
  includes `config.poolId` so MTN provisions the router in the selected project.

### Changed

- Updated gRPC, `golang.org/x/crypto`, and `golang.org/x/net` dependencies.

## [0.2.13] - 2026-06-29

### Added

- Monitoring resources and matching lookup data sources: `mtncloud_contact`,
  `mtncloud_monitoring_check`, `mtncloud_monitoring_group`, and
  `mtncloud_monitoring_alert`, with client support for `/monitoring/*`, payload
  unit tests, generated docs/examples, sweepers, and acceptance tests.

### Fixed

- `mtncloud_contact` notification fields can now be cleared on update by sending
  empty channel values instead of preserving prior API state.

## [0.2.12] - 2026-06-29

### Added

- Governance resources and matching lookup data sources: `mtncloud_role`
  (with a `permission_set` JSON document in the Morpheus role API shape),
  `mtncloud_user` (write-only passwords, role assignment via `role_ids`), and
  `mtncloud_user_group`. Client support for `/roles`, `/users`, and
  `/user-groups`, with payload unit tests and acceptance tests that assert
  renames update in place rather than recreate.

## [0.2.11] - 2026-06-29

### Added

- `mtncloud_task` now supports the `write_attributes` and `nested_workflow` task
  types (the remaining upstream task types the MTN token can actually create).
  Appliance-side scripting types (groovy, ruby, javascript) are intentionally
  omitted because the API denies creating them with this token.

## [0.2.10] - 2026-06-29

### Fixed

- Fixed `mtncloud_wiki_page.content` planning for heredocs with a trailing
  newline by treating the API-stored value as semantically equivalent instead of
  mutating the configured plan value.

## [0.2.9] - 2026-06-29

### Fixed

- Restored the standard `tfplugindocs` generation path and removed the
  unnecessary custom docs-generation wrapper.

## [0.2.8] - 2026-06-29

### Added

- Automation resources and matching lookup data sources: `mtncloud_task`
  (single type-discriminated resource covering shell, python, ansible, powershell,
  email, and restart tasks, with per-type config validation), `mtncloud_workflow`
  (operational and provisioning task-sets with ordered member tasks),
  `mtncloud_execute_schedule` (cron schedules), and `mtncloud_job` (run a workflow
  or task on a schedule against instance targets).
- Client support for `/tasks`, `/task-sets`, `/execute-schedules`, and `/jobs`,
  with unit tests covering payload shapes and the job `scheduleMode` encoding.
- Generated documentation, examples, sweepers, and acceptance tests (including a
  rename guard that asserts name changes update in place rather than recreate).

## [0.2.7] - 2026-06-29

### Added

- New resources and matching data sources for budgets, credentials, Cypher
  secrets, environments, IPv4 IP pools, key pairs, network domains, scale
  thresholds, and wiki pages.
- Client support for the new MTN Cloud API areas, including shared query helpers.
- Generated documentation and examples for the new resources and data sources.
- Architecture and contribution documentation for provider development.
- Provider, resource, client, sweep, and acceptance-test helpers covering the
  expanded provider surface.

### Changed

- Refactored provider configuration, resource/data-source wiring, framework value
  conversions, and diagnostics into shared helpers.
- Standardized computed resource IDs with `UseStateForUnknown` to avoid update
  plans losing known IDs.
- Improved security group rule state handling for API-defaulted or omitted fields
  to reduce apply churn.
- Updated CI/release tooling and dependency versions, including Terraform plugin
  framework packages, GoReleaser, GitHub Actions, golangci-lint, and gRPC.

### Fixed

- Release workflow reruns now replace release assets to avoid stale checksum
  artifacts.

## [0.1.0] - 2026-06-28

Initial release of the MTN Cloud Terraform provider.

### Added

- **Provider configuration** with OAuth (`username`/`password`) or `token`
  authentication, a configurable API `url`, request `timeout`, and `max_retries`.
- Provider-level defaults `group`, `resource_pool`, and `availability_zone` that
  resources inherit unless overridden (resource value wins, AWS-style).
- `default_labels` and `default_tags` merged into every resource via computed
  `labels_all` / `tags_all` so shared metadata applies without per-resource repetition.
- **Resources**
  - `mtncloud_instance` — provisions instances from human-friendly names (group,
    resource pool, instance type, service plan, image) resolved to IDs internally.
  - `mtncloud_network` — manages networks; group/zone/type/resource-pool given by name.
  - `mtncloud_security_group` and `mtncloud_security_group_rule`.
  - `mtncloud_storage_bucket` — S3-compatible bucket; `secret_key` is write-only
    (the API never returns it).
  - `mtncloud_archive_bucket` — archive bucket backed by a storage provider.
- **Data sources** — `mtncloud_group`, `mtncloud_resource_pool`,
  `mtncloud_service_plan`, `mtncloud_instance_type`, `mtncloud_virtual_image`,
  `mtncloud_network`, `mtncloud_security_group`.
- **Plan-time validation** — CIDR blocks, port ranges, protocol/direction/policy
  enums, visibility and retention-policy values, VLAN range, and positive
  day/timeout values.
- Automatic retry with exponential backoff and jitter (429 on any method; 5xx and
  network errors on GETs only) honoring `Retry-After`.
- Import support for all resources via `terraform import`.

[Unreleased]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.7.0...HEAD
[0.7.0]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.6.5..v0.7.0
[0.6.5]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.6.4...v0.6.5
[0.6.4]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.6.3...v0.6.4
[0.6.3]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.6.2...v0.6.3
[0.6.2]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.6.1...v0.6.2
[0.6.1]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.3.1...v0.4.0
[0.3.1]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.2.16...v0.3.0
[0.2.16]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.2.15...v0.2.16
[0.2.15]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.2.14...v0.2.15
[0.2.14]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.2.13...v0.2.14
[0.2.13]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.2.12...v0.2.13
[0.2.12]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.2.11...v0.2.12
[0.2.11]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.2.10...v0.2.11
[0.2.10]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.2.9...v0.2.10
[0.2.9]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.2.8...v0.2.9
[0.2.8]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.2.7...v0.2.8
[0.2.7]: https://github.com/mahveotm/terraform-provider-mtncloud/compare/v0.1.0...v0.2.7
[0.1.0]: https://github.com/mahveotm/terraform-provider-mtncloud/releases/tag/v0.1.0
