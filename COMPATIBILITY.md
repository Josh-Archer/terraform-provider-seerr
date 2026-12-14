# Compatibility Matrix

See the full [Version Compatibility Guide](docs/guides/compatibility.md) for detailed compatibility tables and version constraints, and the [Stability and Breaking-Change Policy](docs/guides/stability-and-breaking-changes.md) for SemVer 2.0 commitments.

## Quick Summary

- **Verified Targets**: Seerr `v3.5.2` (also tested: `v3.4.1`), legacy Jellyseerr `v2.7.3`, Overseerr `v1.35.0`
- **OpenTofu**: `>= 1.6.0` (`registry.opentofu.org/josh-archer/seerr`)
- **Terraform**: `>= 1.5.0` (`registry.terraform.io/josh-archer/seerr`)
- **Protocol**: Terraform Plugin Framework Protocol 6.0
- **Legacy Targets**: Jellyseerr and Overseerr stay supported throughout `v2.x`. See the [legacy target sunset criteria](docs/guides/compatibility.md#legacy-target-sunset) and the [planned `v3.0.0` removals](docs/guides/stability-and-breaking-changes.md#planned-v300-removals).
- **Automated Monitoring**: Weekly OpenAPI drift detection, daily release comparison, public provider schema contract gating, and a three-image pull-request compatibility matrix.
