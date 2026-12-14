# Stability and Breaking-Change Policy

This document defines the formal API stability, backward-compatibility, and breaking-change policy for the `seerr` OpenTofu and Terraform provider starting with `v1.0.0`.

---

## 🎯 Semantic Versioning (SemVer 2.0) Contract

Starting with **`v1.0.0`**, the `seerr` provider strictly follows [Semantic Versioning 2.0.0](https://semver.org/). Version numbers follow the `MAJOR.MINOR.PATCH` format:

```text
v<MAJOR>.<MINOR>.<PATCH>
```

| Component | Trigger | Compatibility Commitment |
| :--- | :--- | :--- |
| **`MAJOR`** | Breaking schema changes, removed resources, or backwards-incompatible state modifications. | Incompatible API changes; migration guide and state upgraders provided. |
| **`MINOR`** | New managed resources, new data sources, new optional attributes, or backward-compatible capabilities. | 100% backward compatible with prior minor releases in the same major line. |
| **`PATCH`** | Bug fixes, documentation updates, performance improvements, and security patches. | 100% backward compatible; drop-in replacement. |

---

## 🔍 Breaking vs. Non-Breaking Taxonomy

To ensure zero unexpected plan drift or apply failures across version upgrades, all changes are categorized against the following taxonomy:

### ❌ Breaking Changes (Requires `MAJOR` Version Bump)

The following changes are strictly prohibited in `MINOR` and `PATCH` releases and may only occur across major version increments:

1. **Resource & Data Source Removal**:
   - Deleting or renaming an existing resource (e.g. `seerr_user`) or data source (e.g. `data.seerr_about`).
2. **Schema Attribute Removal or Renaming**:
   - Removing any existing attribute from a resource or data source schema.
   - Renaming an attribute without retaining an alias or deprecated fallback.
3. **Attribute Type Modifications**:
   - Changing the underlying framework type of an existing attribute (e.g., changing a `types.StringType` to `types.Int64Type` or `types.ListType`).
4. **Tightening Validation Rules**:
   - Adding stricter regex constraints, lower upper bounds, or reducing allowable string sets that cause previously valid configurations to fail validation during `terraform plan`.
5. **Adding Required Attributes**:
   - Introducing a new attribute marked `Required: true` without an automatic default, computed fallback, or migration path.
6. **Altering `ImportState` Identifiers**:
   - Changing the format, delimiter, or parsing behavior of import IDs (e.g., changing composite ID delimiters from `/` to `:`).
7. **Retiring State Upgraders Prematurely**:
   - Removing any active state upgrader (`ResourceWithUpgradeState`) for prior state schema versions before a major release boundary.
8. **Plan Modifier Inversions**:
   - Adding `RequiresReplace()` to an attribute that previously updated in place, forcing resource recreation on existing infrastructure.

---

### ✅ Non-Breaking Changes (Permitted in `MINOR` and `PATCH` Releases)

The following changes are backward-compatible and permitted in minor or patch releases:

1. **New Primitives**:
   - Introducing new resources, data sources, or utility functions.
2. **New Optional Attributes**:
   - Adding new attributes marked `Optional: true` or `Computed: true`.
3. **Relaxing Constraints**:
   - Expanding allowed value ranges, widening regex validators, or supporting new enum values.
4. **State Schema Upgraders**:
   - Adding new `StateUpgrader` functions to migrate legacy state shapes transparently without user intervention.
5. **Deprecation Warnings**:
   - Emitting diagnostic warnings on attributes planned for eventual sunset via `DeprecationMessage`.
6. **Error Message & Diagnostic Clarifications**:
   - Improving contextual information in diagnostic errors returned to the user.

---

## ⏳ Deprecation Lifecycle & Sunset Policy

Features and attributes are never removed abruptly. Any deprecation follows a structured two-stage lifecycle:

```mermaid
flowchart LR
    A["Active & Supported<br/>(Normal Usage)"] -->|Stage 1: Minor Release| B["Deprecated<br/>(Emits Warning, Fully Functional)"]
    B -->|Stage 2: Next Major Release (v3.0.0)| C["Removed<br/>(Clean Sunset)"]
```

### Stage 1: Deprecation Notice (Minor Release)
- The attribute or resource is marked with `DeprecationMessage` in its Plugin Framework schema definition.
- Terraform and OpenTofu emit a non-blocking diagnostic warning during `plan` and `apply` explaining the replacement pattern.
- The feature remains **fully functional** and supported for **at least two minor versions** (`>= 2 minor versions`) prior to removal.

### Stage 2: Removal (Major Release)
- The deprecated item is removed only at the next `MAJOR` release boundary (currently `v3.0.0`).
- A comprehensive **Migration & Upgrade Guide** accompanies the release, detailing before-and-after HCL examples.

---

## Planned `v3.0.0` Removals

This section is the removal list for the next major release. It is a plan, not a schedule: **`v2.x` stays non-breaking**, nothing below is removed in a `2.x` minor or patch release, and `v3.0.0` is cut only after maintainers approve a major release milestone. Until then every item keeps working exactly as it does today and only emits a deprecation warning.

The list is derived from the `DeprecationMessage` declarations in `internal/provider` (`git grep -n DeprecationMessage -- internal/provider`). A deprecation added later joins this list once it has shipped in at least two minor versions.

### Removed resource and data source

| Item | Behaviour in `v2.x` | Replacement |
| :--- | :--- | :--- |
| `seerr_user_invitation` (resource) | Create, update and import fail. Refresh drops existing state and delete succeeds, both with a warning. No API requests are made. | `seerr_user` to create local users. Seerr has no invitation API. |
| `seerr_user_invitations` (data source) | Reading fails without making API requests. | None. Seerr has no invitation API. |

### Removed `seerr_main_settings` attributes

Each attribute is removed from both the `seerr_main_settings` resource and the `seerr_main_settings` data source.

| Deprecated attribute | Replacement |
| :--- | :--- |
| `trust_proxy` | `trust_proxy` on `seerr_network_settings` |
| `csrf_protection` | `csrf_protection` on `seerr_network_settings` |
| `image_proxy` | `cache_images` |
| `region` | `streaming_region` and `discover_region` |
| `plex_login` | `media_server_login` |
| `movie_requests_enabled` | `partial_requests` and `seerr_user_quota` |
| `series_requests_enabled` | `partial_requests` and `seerr_user_quota` |
| `enable_report_an_issue` | None. Seerr v3 no longer exposes the value from `/api/v1/settings/main`. |
| `movie_request_limit` | `seerr_user_quota` |
| `series_request_limit` | `seerr_user_quota` |

These attributes are the Jellyseerr and Overseerr spellings of settings that Seerr v3 renamed, moved, or dropped. They are removed together with the legacy targets described in the [legacy target sunset](compatibility.md#legacy-target-sunset), not before.

### Migration guidance

Do the following on the last `v2.x` release, before changing the provider version constraint to `~> 3.0`. A configuration that plans without deprecation warnings on `v2.x` needs no further change for these removals.

1. **Deprecated `seerr_main_settings` attributes**: set the replacement attribute and delete the deprecated one from the configuration. `image_proxy`, `region`, and `plex_login` conflict with their replacements, so a configuration cannot set both. For `trust_proxy` and `csrf_protection`, move the value to a `seerr_network_settings` resource. For request limits, manage them with `seerr_user_quota`. Then run `plan` and `apply` and confirm the plan is empty.
2. **`seerr_user_invitation`**: delete the resource block and apply. Refresh already drops the stored state in `v2.x`, so nothing is destroyed upstream. To drop the state entry without an apply, run `terraform state rm <address>` (or `tofu state rm <address>`), or use a `removed` block with `lifecycle { destroy = false }` (Terraform and OpenTofu `1.7` or later). This must happen before the upgrade: once the resource type no longer exists in the provider, a state that still contains it fails to plan.
3. **`seerr_user_invitations`**: delete the data source block and every reference to it. Data sources leave nothing in state to migrate.
4. **Outputs and modules**: remove references to the deprecated attributes from outputs, locals, and module inputs, including `data.seerr_main_settings` reads.

`v3.0.0` ships with a migration guide that repeats these steps with before-and-after HCL, and with the state upgraders needed for any other state shape change made in that release.

### Not on the removal list

Nothing else is currently planned for removal in `v3.0.0`. In particular, no import ID format change, no rename of a remaining resource or attribute, and no removal of the generic `seerr_api_object` resource or `seerr_api_request` data source is planned. Any addition to the removal list follows the deprecation lifecycle above first.

---

## 🚦 Release Gate: Semantic Changes and Consumer Replay

A change to the *meaning* of an existing attribute (for example, "`0` now means unlimited and `null` means the global default") is not a bug fix for release purposes, even when it is committed as `fix:`. It must ship as at least a **`MINOR`** release (never a patch) and the changelog entry must include an **Upgrade note** describing the old and new behaviour and any configuration change consumers need. Use a `feat:` commit, or `fix!:` / a `BREAKING CHANGE:` footer when existing configurations stop applying cleanly.

Promoting a release candidate (`-rc`) to a stable tag is gated on **Consumer Replay**. It applies a sanitized copy of a real consumer configuration (`test/consumer/arr-config/`) to a disposable Seerr with the candidate provider installed from a local build (filesystem mirror), requires `tofu plan -detailed-exitcode` to exit `0` afterwards, then applies with the previously published provider from the registry, upgrades to that local build, and requires a clean re-plan again. The candidate version is not installed from the registry, because that version is published only after promotion. A successful Consumer Replay check on the tagged commit satisfies the Release workflow. If that check is missing or failed, the workflow runs the same replay against the tagged source before promoting. The tested Seerr versions are kept in step with `.github/upstream-compatibility.json` by `scripts/check_compat_matrix.py`.

---

## 🛡️ Release Gate: Public Provider Schema Comparison & Semantic Review

To prevent coordinated code and test edits from silently modifying or removing public provider contracts, CI compares normalized candidate schemas against the previous stable release via `scripts/compare-provider-schemas.sh` and `internal/provider/resource_schema_contract_test.go`:

1. **Normalized Contract Comparison**:
   - Compares resources, data sources, and provider blocks against the latest published release.
   - Detects removed resources, removed data sources, removed attributes, type alterations, newly required attributes, and lost sensitive markings.
   - Ignores documentation, description, and key-ordering changes to eliminate false positives.
   - Produces a structured Markdown PR artifact detailing compatibility risks.

2. **Intentional Contract Change Governance**:
   - If backward-incompatible schema changes are detected, CI requires an explicit reviewed migration note (via `--migration-note` / `SEERR_SCHEMA_MIGRATION_NOTE`) and a target version decision consistent with SemVer 2.0 (`MAJOR` bump). Pull requests failing these criteria are blocked.

3. **Complementary Verification Requirements (Why Schema Diff Alone Is Not Enough)**:
   > [!IMPORTANT]
   > **Schema comparison detects structural contract differences, but schema diff alone does NOT prove compatibility.**
   > - **Semantic Review**: A schema diff cannot detect semantic changes such as altered quota interpretations (`0` vs `null`), changed default behaviours, or modified API interaction semantics. All semantic alterations require explicit engineering review and changelog upgrade notes.
   > - **Consumer Upgrade Replay**: Safe deserialization and plan stability across provider versions must be verified through the Consumer Upgrade Replay suite (`scripts/test-consumer-replay.sh`). Both structural schema diff and behavioral replay are mandatory.

---

## 🔄 State Schema Migration Policy

State resilience is guaranteed across version upgrades through the following rules:

1. **Automatic In-Place Upgrades**:
   - When a resource's internal state schema changes, the provider increments its schema version and registers a state upgrader function implementing `resource.ResourceWithUpgradeState`.
   - Running `terraform plan` or `tofu plan` automatically migrates stored state to the latest schema version without requiring `terraform state rm` or manual JSON edits.
2. **Upgrader Retention**:
   - All state upgraders are retained across the entire major version lifecycle (`v1.x.x`). A user upgrading from `v1.0.0` to `v1.15.0` will experience smooth, chained state migrations.
3. **Semantic Diff Suppression**:
   - Computed attributes and list orderings are normalized during `Read` to prevent false drift when upstream APIs return unordered sets or omitted defaults.

---

## 🌐 Upstream Dialect & Drift Policy

The provider maintains compatibility with **Seerr**, **Jellyseerr**, and **Overseerr**:

1. **Dialect Graceful Degradation**:
   - If a resource target is unsupported by an upstream dialect (e.g., managing Jellyfin settings on an Overseerr instance), the provider returns a descriptive diagnostic error identifying the target dialect limitation rather than an unhandled panic.
2. **Upstream Schema Drift Guardrails**:
   - Weekly automated OpenAPI diff checks (`.github/workflows/openapi-drift.yml`) monitor upstream API changes.
   - Daily release watchers (`.github/workflows/upstream-watch.yml`) verify tag parity.
3. **Forward Compatibility Primitives**:
   - Generic fallback resources (`seerr_api_object`, `seerr_api_request`) remain available so users can automate new or experimental upstream endpoints before dedicated typed resources are released.

---

## 📋 Summary Checklist for Contributors

When submitting changes, ensure your PR complies with:

- [ ] Does this change remove, rename, or alter the type of any existing schema attribute? *(If yes, reject or re-architect as backward-compatible).*
- [ ] Does this change add a `Required: true` field to an existing resource? *(If yes, make it `Optional` with a sensible default).*
- [ ] Does this change modify `ImportState` parsing logic? *(If yes, preserve backward-compatible ID formats).*
- [ ] Are deprecations accompanied by a `DeprecationMessage` pointing to the replacement attribute?
- [ ] Does public schema comparison pass against the previous stable release? *(If breaking changes are intentional, is an explicit migration note provided and version bumped to major?)*
- [ ] Does this change the meaning of an existing attribute (defaults, null/zero semantics)? *(If yes, conduct semantic review, ship as a minor release with a changelog upgrade note, and confirm Consumer Replay passes).*
- [ ] Have all unit tests and `test-all-locally.sh` checks passed with zero regressions?
