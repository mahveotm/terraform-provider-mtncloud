# Verify a PostgreSQL application restore

Use this exercise to test recovery of four synthetic transfers on disposable
MTN Cloud guests. A separate runner captures an archive, restores it on
another VM and signs the [two recovery records](../../docs/guides/snapshot-recovery.md#record-format)
consumed by `mtncloud_recovery_readiness`. Terraform never receives a signing
key, SSH credential or archive. The verifier makes read-only MTN API calls.
Its trusted adapter creates databases on the guests.

The drill covers the sample ledger only. It does not establish that the entire
VM, every database, native MTN backups or a production service can recover.
Use a dedicated test key, backup series and project. Never trust this test
key for production promotion.

## Set up an independent runner

1. Prepare two disposable, running Linux VMs in the same test tenant and
   project. Each needs a single root disk, a single private NIC on its own
   dedicated network, PostgreSQL 16, the matching client tools, Python 3.9+
   and a synchronized clock. Keep PostgreSQL on loopback or Unix sockets.
   Keep both VMs until the Terraform review finishes.
2. Check effective firewall, routing, egress and access to production
   independently. The verifier checks visible VM and router membership,
   peering labels, public address fields and automatic public assignment
   before and after each operation. It permits one dedicated outbound router
   per private network. The console cannot prove packet-level isolation or
   reveal routes outside the caller's inventory. Use a role that can read
   the tenant's VM, network and router details.
3. Provide an approved private management path from a trusted Unix runner
   outside both guests. The [example adapter](adapter.py) uses SSH as the
   guest's `postgres` user with local peer authentication. Restrict this
   test-only login to the runner. Use a dedicated SSH identity in each
   host's SSH configuration and pin each host key independently in
   `known_hosts`. Confirm the mapping from MTN VM IDs to SSH destinations
   out of band. The adapter trusts this mapping. Two aliases alone do not
   prove two hosts. The [standby example](README.md) supplies no SSH path.
4. Create `~/.config/mtncloud-drill/hosts.json` with mode `0600` and a
   distinct alias for each verified VM. Replace these example IDs.

```json
{"201":"drill-source","305":"drill-target"}
```

Only an approved operator should control the executable, guest mapping,
runner account, working directories and signing key. A trusted adapter runs
as the verifier user. It can access that user's files even though the CLI
passes only `PATH` in its environment. Keep the runner separate from
untrusted pull requests and archive writers. Restore only archives produced
by this test. PostgreSQL restores can execute code.

## Run capture and restore

Run these Bash commands from the repository root. Use a protected token file
for the intended tenant. Replace the example IDs. The backup ID identifies
an external series that you assign to this drill. The project ID is numeric.

```bash
set -eu
umask 077
work="$(mktemp -d)"
work="$(cd "$work" && pwd -P)"
go build -o "$work/verifier" ./cmd/mtncloud-recovery-verifier
openssl genpkey -algorithm ED25519 -out "$work/test.pem"
public_key="$("$work/verifier" public-key -key "$work/test.pem")"
review="$(openssl rand -hex 16)"
common=(
  -token-file /run/secrets/mtn-token -tenant 7001 -principal 9 -project 41
  -backup 42 -review "$review" -key "$work/test.pem"
  -adapter "$PWD/examples/disaster-recovery-drill/adapter.py"
  -capture "$work/capture"
)
"$work/verifier" capture "${common[@]}" -instance 201 -network 81
"$work/verifier" restore "${common[@]}" -instance 305 -network 82 -out "$work/evidence"
```

Pin the public key from the protected runner separately from evidence delivery.
For repeated drills, provision a dedicated Ed25519 PKCS#8 PEM key with
permissions `0400` or `0600` outside the workspace. Use a fresh unpredictable
review ID and new directories on each run. Each command has a 30-minute
timeout. Check for partial guest work and local files after a failure.

- **Capture** creates a fresh database, seeds eight postings and reads
  `GET /ledger/summary` on loopback. The [application](ledger.py) checks
  transaction order, paired debit and credit amounts and all four balances.
  The adapter streams a custom `pg_dump` archive to `database.dump`.
  The verifier signs `capture.jws` with the archive digest, reviewed source,
  ledger digest, count and last transaction timestamp. This handoff expires
  after 24 hours.
- **Restore** verifies the signed handoff and archive before running the
  adapter. The target VM, network and disk must differ from the source.
  The adapter runs `pg_restore` in a fresh database and makes the same
  application read. The verifier checks each observation against a fresh
  nonce and VM ID. The archive, transaction count, timestamp and ledger
  digest must match before it writes `backup.jws` and `drill.jws`. Both
  expire with the original capture. Supply only these two files to Terraform.
- **Timing** starts the simulated outage when capture is sealed. Observed
  RPO measures the interval from the latest recovered transaction to that
  point. Observed RTO includes the wait for a target and ends when the
  verifier receives the validated application response. Pre-provisioned
  targets exclude earlier preparation time. Terraform rounds up to minutes
  and evaluates the configured objectives separately.

## Review and clean up

In the [readiness example](../../docs/data-sources/recovery_readiness.md#example-usage),
set `instance_id` to `201` and `backup_id` to `42` for the IDs above. Supply
`review` as `review_id`, the pinned `public_key` as `evidence_public_key`,
and the two absolute receipt paths under `$work/evidence`. Choose your
limits and enforce `self.ready` in the postcondition. The provider checks
the live source VM and both disk lists. If capacity requires deleting the
source before restore, the CLI can verify the independent capture, but
Terraform cannot approve a missing source.

Retain only the authorized evidence. Remove the temporary runner directory,
test key, guest mappings and test identities. Destroy the dedicated VMs,
disks, routers and networks from their own states. Check the console for
leftovers. The CLI never deletes infrastructure or replaces a database.

## Adapter contract

To use another trusted guest transport, supply an absolute executable path.
It receives `capture|restore INSTANCE_ID NONCE ABSOLUTE_ARCHIVE_PATH`.
Authenticate the selected guest, reject unapproved IDs and create a new
database for each operation. Capture must write a new regular custom archive
with mode `0600`. Restore must read exactly that archive. Exit nonzero on any
error. On success print one JSON object of up to 4 KiB with exactly these
fields and no other output.

| Field | Value |
| --- | --- |
| `instance_id` | Numeric ID of the authenticated guest |
| `nonce` | Fresh 32-character hexadecimal challenge from the CLI |
| `archive_sha256` | Lowercase SHA-256 of the bytes captured or restored |
| `sha256` | Lowercase SHA-256 of the canonical application rows |
| `transactions` | Positive integer count from the application |
| `recovered_through` | RFC 3339 time of the last consistent transaction |
