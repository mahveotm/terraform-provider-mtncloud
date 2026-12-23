---
page_title: "MTN Object Storage"
description: "Manage dedicated MOS buckets and small files through the S3 API."
---

# MTN Object Storage

Use [`mtncloud_mos_bucket`](../resources/mos_bucket.md) to manage a bucket
in MTN Object Storage (MOS) and [`mtncloud_mos_object`](../resources/mos_object.md)
for individual files up to 16 MiB. A [console storage registration](../resources/storage_bucket.md)
has a separate lifecycle. Removing a registration leaves MOS objects in place.
The [placement policy](https://registry.terraform.io/providers/mahveotm/mtncloud/latest/docs#tenant-and-placement-controls) limits
console registrations. Its `storage_origins` list does not restrict direct
S3 requests. Control those through the MOS credentials and endpoint.

## Configure access

1. [Configure console authentication](getting-started.md). Verify the trusted
   HTTPS origin for your storage account independently of secret metadata.
   Set `MTN_MOS_ENDPOINT` to that origin, including a port if needed.
   Do not include a bucket, path, query, credentials or fragment.
2. For Cypher, use a verified HTTPS console and one tenant MOS credential
   pair. The configured origin must match the public or private endpoint URL
   entry in the same group. The provider reads existing keys only.
   Alternatively inject both `MTN_MOS_ACCESS_KEY` and `MTN_MOS_SECRET_KEY`
   into the runner environment. A partial override is rejected.
3. Check access with the data source below. MOS must allow a signed bucket
   listing that identifies the owner. Object access also requires read
   permission, including during refresh. Use a runner with private DNS,
   routing and a trusted certificate chain for a private endpoint.
   Keep the same endpoint and owner throughout a resource's lifecycle.

## Upload one file

Place a non-sensitive `index.html` file alongside the Terraform configuration
before planning. Keep the same file available on the apply runner. Replace
the bucket name with a unique name and reserve the object key for this
configuration. To verify access without provisioning, use just the
[`mtncloud_mos_access`](../data-sources/mos_access.md) data source.

```terraform
data "mtncloud_mos_access" "current" {
  lifecycle {
    postcondition {
      condition     = self.configured
      error_message = "Verify MOS access before deploying assets."
    }
  }
}

resource "mtncloud_mos_bucket" "assets" {
  name = "replace-with-a-unique-bucket"
}

resource "mtncloud_mos_object" "page" {
  bucket           = mtncloud_mos_bucket.assets.name
  key              = "web/index.html"
  source           = "${path.module}/index.html"
  sha256           = filesha256("${path.module}/index.html")
  exclusive_writer = true
}
```

## Protect existing data

Use a dedicated bucket and a single writer per key. Serialize applies and
prevent external writes. The provider sends conditional requests and checks
the current ETag, but a live gateway accepted stale If-Match headers on
updates and deletes. Another writer can still race the final request.
Use immutable keys for shared deployments.

Only enable `exclusive_writer` when this configuration controls the key.
For an existing protected object, apply the flag with unchanged contents
before changing the file or destroying it. Object refresh downloads up to
16 MiB plus one byte to enforce the size limit. State includes the path,
digest, ETag, endpoint and owner fingerprint. Protect state and plan files.

Import a bucket by name and an object by `bucket/key`. Supply the matching
local file after import. If a write times out, inspect the exact key and
refresh or import before retrying. Deleting a bucket requires an empty
bucket. Remove unmanaged objects and any retained versions separately.
The provider never force-empties a bucket.

MOS must list the bucket under the signed account. Access to a shared bucket
alone is insufficient. The provider checks ownership on each operation and
may reuse Cypher credentials in memory for up to 30 seconds in one session.
If the remote ETag or digest changes independently, refresh stops before
adopting the new content. Inspect and back up the file, then remove the
old state binding and reimport the verified key to accept the change.
