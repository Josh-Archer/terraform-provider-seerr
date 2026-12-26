# Release Gates and Registry Sync Runbook

This document describes the automated release gates in `.github/workflows/release.yml` and how to recover from a missed HashiCorp Terraform Registry sync without deleting tags or GitHub releases.

## Release Asset Completeness Gate

`scripts/check-release-state.sh` inspects the GitHub Release for `RELEASE_TAG` before GoReleaser runs:

- A release is considered **already published** only when `draft == false` and all required registry assets are present:
  - `*_SHA256SUMS`
  - `*_manifest.json`
  - `*_SHA256SUMS.sig` (required on `Josh-Archer/terraform-provider-seerr`)
- If a published release is missing any required asset (for example, an incomplete or unsigned upload), `check-release-state.sh` reports `published=false` so GoReleaser (`mode: keep-existing`, `replace_existing_artifacts: true`) can upload the missing signed assets **without deleting the git tag or GitHub release**.
- Non-404 GitHub API failures fail closed (exit 1).

## HashiCorp Terraform Registry Indexing Gate

`scripts/verify-terraform-registry.sh` runs in `.github/workflows/release.yml` for stable releases on `Josh-Archer/terraform-provider-seerr` (prereleases are skipped because `registry.terraform.io` does not index prereleases):

- Polls `https://registry.terraform.io/v1/providers/josh-archer/seerr/versions` until the exact version appears in `.versions[].version` or the timeout expires (20 minutes for a fresh publish, 60 seconds when re-dispatching an already-published tag).
- **Never treats an unreachable or invalid registry response as success.** Network failures, non-2xx HTTP responses, or malformed JSON fail closed.
- Fails loudly with a `::error::` annotation if the signed stable release never appears on `registry.terraform.io`, preventing missed syncs from going unnoticed.

## Why a Signed Release Can Appear on OpenTofu but Not `registry.terraform.io`

- **OpenTofu Registry** (`registry.opentofu.org`) actively polls GitHub Releases on a schedule, so any published GitHub release with valid assets is picked up automatically.
- **HashiCorp Terraform Registry** (`registry.terraform.io`) relies on GitHub `release: published` event delivery (or an explicit owner resync) and does **not** self-heal when a sync event is missed or dropped.

## Owner Recovery Runbook (Missed HashiCorp Registry Sync)

When a stable GitHub release has `*_manifest.json`, `*_SHA256SUMS`, and a valid `*_SHA256SUMS.sig` signed with the registered GPG key (`A7923AA8E9FE751C`), but `registry.terraform.io` returns HTTP 404 for that version:

1. **Do NOT delete the git tag or GitHub release.** Deleting or re-creating tags/releases breaks existing consumers and OpenTofu checksums.
2. Open the provider page on the HashiCorp Terraform Registry as a repository/provider owner:
   `https://registry.terraform.io/providers/josh-archer/seerr`
3. Select **Manage** -> **Resync** (or redeliver the `release: published` webhook event from GitHub).
4. Re-run **Registry Install Check** (`.github/workflows/registry-install.yml`) or re-dispatch **Release** (`.github/workflows/release.yml`) for the affected tag to verify `registry.terraform.io` serves the version and `terraform init` succeeds with signature verification enabled.
