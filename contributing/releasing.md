# Releasing the provider

## Prepare the release

1. Review [Unreleased](../CHANGELOG.md#unreleased) and the
   [verification matrix](../docs/guides/support.md). Record compatibility
   changes, migration steps and any remaining live verification limits.
2. Run the [local checks](testing.md) from a checkout with release tags.
   Review the generated documentation and the [GoReleaser configuration](../.goreleaser.yml).
3. Finalize the version and date in the changelog. Confirm the intended
   commit is on `main` and its checks passed before tagging it.

## Publish and verify

Pushing a `v`-prefixed semantic version tag triggers the
[release workflow](../.github/workflows/release.yml). Use a signed tag
on the reviewed commit, for example `v1.2.3` or `v1.2.3-rc.1`. Verify the
tag locally and push only that tag when ready to publish.

The workflow validates the tag and runs CI on its commit. Only the
publishing job has repository write permission. It verifies dependencies
and scans the packaging toolchain before importing the signing key.
GoReleaser builds the archives and signs the checksum file.

Check that the release contains the expected platform archives, checksums
and signature. Verify the signature with the trusted public key, then verify
the archive checksums. In a clean Terraform directory without development
overrides, pin `mahveotm/mtncloud` to the release and run `terraform init`.
Confirm the Registry resolves the expected version and signing identity.

## Candidate checklist

Record the commit, CLI version and test date with the results. Keep
provider credentials, plans and inventory details out of release notes.

- [ ] Run the compatibility fixture against the selected baseline.
      Separately import representative disposable objects and check for
      unexpected replacement. Upgrade tests alone missed import defects.
- [ ] Review the [support levels](../docs/guides/support.md#support-levels)
      against the [dated evidence](verification-records.md). Identify
      earlier-build evidence, quota blocks and simulation-only results.
- [ ] Rehearse the [first plan](../docs/guides/getting-started.md) and
      confirm that the documented version constraint selects the intended
      release. Use an exact version in the post-publication check.
- [ ] For each authorized live run, reconcile resource IDs and dependent
      objects against the initial inventory. Document unresolved ownership
      or charges before proceeding.
- [ ] After publication, verify the signed tag target, checksum signature,
      archives and Registry installation. Run validation and a read-only
      plan using the installed package with development overrides disabled.
