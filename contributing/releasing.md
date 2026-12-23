# Releasing the provider

## Prepare the release

1. Review [Unreleased](../CHANGELOG.md#unreleased) and the
   [verification matrix](../docs/guides/support.md). Record compatibility
   changes, migration steps and any remaining live verification limits.
2. Run the [local checks](testing.md) from a checkout with release tags.
   Review the generated documentation and the [GoReleaser configuration](../.goreleaser.yml).
3. Move shipped entries from `Unreleased` into the dated version section.
   Update the comparison links. Check [provider requirements](../examples/provider/provider.tf)
   against the features used by each example. Test the [quick start](../README.md#quick-start)
   with the candidate package before publication and the Registry package
   afterward. Keep version transition notes in the [guide for existing workspaces](../templates/guides/upgrading.md.tmpl).
4. Confirm the intended commit is on `main` and its checks passed before
   tagging it.

## Rehearse the package layout

Use a clean checkout and a fresh output directory. Choose an unpublished
candidate version so a local build cannot be confused with a stable release.
The temporary GoReleaser configuration overrides only the snapshot version
and output path. Snapshot mode skips publication. GoReleaser checksums the
manifest but only stages it under its release name when publishing, so copy
it explicitly for this check.

```sh
set -eu
work=$(mktemp -d)
version=0.7.0-rc.0
cp .goreleaser.yml "$work/candidate.yml"
printf '\nsnapshot:\n  version_template: %s\ndist: %s/dist\n' "$version" "$work" >> "$work/candidate.yml"
goreleaser check
goreleaser release --snapshot --skip=sign --config "$work/candidate.yml"
cp terraform-registry-manifest.json "$work/dist/terraform-provider-mtncloud_${version}_manifest.json"
python3 scripts/check_packages.py "$work/dist" "$version"
```

The checker expects all 12 platform ZIPs, one correctly named provider
executable per archive and the versioned manifest. It checks all digests,
ZIP integrity and Unix execute permissions. It does not authenticate a
release or run the cross-compiled binaries. Keep the platform list in
`scripts/check_packages.py` in sync with intentional packaging changes.

Install the host archive through a Terraform filesystem mirror in a fresh
directory with an exact version constraint and no development overrides.
Run validation and the read-only group plan. In a separate disposable
workspace, preserve the stable lock file and state, change only the version
constraint and run `terraform init -upgrade`. Require a clean
`terraform plan -detailed-exitcode` before any writes. Verify cleanup and
remove the temporary mirror, state and package directory after the run.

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
the archive checksums. Run `python3 scripts/check_packages.py DIR VERSION`
on the downloaded assets after signature verification, using the version
without its leading `v`. In a clean Terraform directory without development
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
