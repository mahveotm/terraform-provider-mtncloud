---
page_title: "Independent block storage"
description: "Verify storage capabilities and retain data disks across server changes."
---

# Independent block storage

Manage an independent disk with [`mtncloud_volume`](../resources/volume.md)
and its connection to a stopped HVM server with
[`mtncloud_volume_attachment`](../resources/volume_attachment.md). Use the
compute server ID for the attachment. The VM instance ID can differ.

Use [storage servers](../data-sources/storage_servers.md) and
[volume types](../data-sources/storage_volume_types.md) to identify candidate
storage. A visible VM disk type does not establish
permission to create independent volumes. Planning checks the block
storage server picker. An empty picker prevents creation. Some backends
also require a storage group. Verify placement with your administrator.

`mtncloud_storage_volume` looks up a disk by ID or unique name.
`mtncloud_storage_volumes` lists disks including VM boot disks. A missing
encryption flag means the encryption state is unknown. Use instance
`data_volumes` for ordinary OpenStack VM disks. Never manage a single
disk through both resources.

## Retain data during a move

1. Back up the filesystem and verify the backup. Unmount it and stop the
   HVM server. Confirm you have access to the compute server API.
2. Remove just the attachment and apply. Verify the disk is detached.
3. Keep the volume resource while replacing the server. Attach it to
   the new stopped server. Check its UUID and filesystem before mounting.
   Never format a retained disk.
4. To expand, detach first and increase `size_gib`. Grow the guest
   filesystem separately. Shrinking and automatic replacement are blocked.

## Retire a volume

Detach it first. Apply the exact existing ID as `delete_volume_id` in a
separate change. Then destroy the volume. The provider checks the UUID,
size, root and multi-attach flags, controller and references before deletion.
If any required evidence is unavailable, inspect the volume in MTN.

To keep the disk outside Terraform, use Terraform 1.7 or later. Replace
the volume resource with a [`removed` block](https://developer.hashicorp.com/terraform/language/state/remove)
that sets `destroy = false` inside `lifecycle`. Remove references to the
volume and confirm the plan leaves the disk intact. Retained disks may still
incur charges.

Independent writes and HVM attachment are preview features. Live checks
covered inventory and rejected placement. Successful writes were tested
against a simulated API. Standalone disk snapshots are outside this preview.
