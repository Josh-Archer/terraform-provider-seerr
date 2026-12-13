# Version Compatibility Matrix

This document outlines the tested and supported versions of upstream media management servers (Seerr, Jellyseerr, Overseerr) and Infrastructure-as-Code engines (OpenTofu, Terraform).

For SemVer 2.0 commitments, breaking-change rules, and the deprecation lifecycle, refer to the [Stability and Breaking-Change Policy](stability-and-breaking-changes.md).
---

## 📺 Upstream Server Compatibility

The `seerr` Terraform provider targets the Seerr / Jellyseerr / Overseerr REST API (`/api/v1`).

| Server Application | Supported Versions | Tested CI Baseline | Status |
| :--- | :--- | :--- | :--- |
| **Seerr (Unified)** | `v3.0.0` - `v3.5.2` | `seerr/seerr:v3.5.2` | **Tier 1 (Primary Target)** ✅ |
| **Jellyseerr (legacy)** | `v1.7.0` - `v2.7.3` | `fallenbagel/jellyseerr:2.7.3` | **Tier 1 (Legacy Target)** ✅ |
| **Overseerr** | `v1.33.2` - `v1.35.0` | `sctx/overseerr:1.35.0` | **Tier 2 (Supported)** ✅ |

### Verified Release Snapshot (2026-11-14)

Pull requests run OpenTofu integration coverage against all three pinned images above. Seerr runs the stable provider suite. Legacy Jellyseerr runs the same suite except for the post-consolidation blocklist endpoint, which returns 404 on `v2.7.3`. Overseerr runs the common Plex, ARR, request, issue, job, settings, user, and discovery subset because it does not implement Jellyfin/Emby-specific endpoints.

The Seerr `v3.5.2` release OpenAPI specification was compared with `tools/openapi/seerr-api.yml`, and the provider's spec was updated to `v3.5.2` (upstream introduced `WatchlistRequest` and `201` on `POST /watchlist`, which `seerr_watchlist` already satisfies). Upstream `POST /overrideRule/advancedRequest` remains intentionally out of scope as an interactive preview calculation endpoint for user request form UI. Upstream settings additions (`hide_requested` on `seerr_main_settings` and `tags` on `ntfy` in `seerr_notification_agent`) are fully mapped to the provider's resources and data sources.

Seerr `v3.5.2` also hardened `PUT /api/v1/user/{userId}` to return HTTP 403 when an authenticated user attempts to change their own `permissions` bitmask away from its current value. Because API-key authentication acts as the owner account (`user_id = 1`), configuring `seerr_user_permissions` for `user_id = 1` on `v3.5.2+` succeeds when `permissions` matches the owner's stored bitmask (`2` for `Permission.ADMIN` on fresh Seerr instances) and returns HTTP 403 if it differs; non-owner users (`user_id != 1`) remain unrestricted.

Jellyseerr's GitHub repository was consolidated into Seerr after `v2.7.3`. GitHub's redirected `releases/latest` response therefore reports the current Seerr release and must not be interpreted as a new Jellyseerr release. The pinned `fallenbagel/jellyseerr:2.7.3` image is the legacy compatibility baseline.

### Upstream Feature Mapping & API Dialects

1. **Jellyfin & Emby Integration**:
   - Supported on **Seerr** and **Jellyseerr**.
   - Overseerr does not support Jellyfin/Emby settings endpoints (`/settings/jellyfin`, `/settings/emby`); attempting to manage these resources against an Overseerr instance will return an upstream 404.
2. **Plex Integration**:
   - Supported across all three variants (**Seerr**, **Jellyseerr**, **Overseerr**).
3. **Override Rules & Discover Sliders**:
   - Advanced routing by user roles, tags, and languages is supported on Seerr and Jellyseerr.

---

## Legacy Target Sunset

Jellyseerr and Overseerr are legacy targets. Jellyseerr was consolidated into Seerr after `v2.7.3` and receives no further releases, and the provider's primary target is Seerr `v3.x`. Support for both ends in two steps. The criteria below are the published conditions for each step; meeting them does not trigger anything automatically, and each step is a maintainer decision recorded in a pull request that updates this page.

**Throughout `v2.x`, both legacy targets stay supported.** No `2.x` release removes a legacy code path or a deprecated attribute that a legacy target needs.

| Step | What changes | Criteria |
| :--- | :--- | :--- |
| **1. Demotion** (within `v2.x`) | `fallenbagel/jellyseerr:2.7.3` and `sctx/overseerr:1.35.0` leave the pull-request and release blocking gates and run on the scheduled and manually dispatched integration workflow only. A scheduled failure opens a tracking issue instead of blocking merges. The target's status in the table above becomes **Best effort**. | All of: (a) the upstream project has published no release for 12 months, or has been archived or declared end-of-life; (b) the pinned image has passed the pull-request matrix for at least 90 consecutive days with no failure specific to that target; (c) no open issue reports a regression specific to that target; (d) the demotion is announced in the changelog of a `2.x` minor release. |
| **2. Removal** (at `v3.0.0`) | The target leaves `.github/upstream-compatibility.json`, the integration matrix, and this page. Dialect-specific fallbacks and the deprecated `seerr_main_settings` attributes that exist for it are removed. | All of: (a) the target has been demoted for at least two `2.x` minor releases; (b) maintainers have approved a `v3.0.0` milestone; (c) the `v3.0.0` migration guide names the last `2.x` release as the supported provider line for that target. |

The two targets are assessed independently. Jellyseerr already meets criterion 1(a). Overseerr is assessed against its own release history when a demotion is proposed.

After removal, users who still run Jellyseerr or Overseerr pin the provider to the last `2.x` release (`version = "~> 2.0"`). That line continues to work against the pinned legacy versions but receives no new features.

The attributes and resources removed in `v3.0.0`, and how to migrate off them, are listed in [Planned `v3.0.0` Removals](stability-and-breaking-changes.md#planned-v300-removals).

---

## 🛠️ Infrastructure as Code (IaC) Engine Compatibility

The provider is built on the official **Terraform Plugin Framework (Protocol v6)**.

| IaC Tool | Supported Versions | Protocol Version | Registry Namespace |
| :--- | :--- | :--- | :--- |
| **OpenTofu** | `>= 1.6.0` (tested `1.8.x` - `1.11.x`) | `Protocol 6.0` | `registry.opentofu.org/josh-archer/seerr` |
| **HashiCorp Terraform** | `>= 1.5.0` (tested `1.5.x` - `1.11.x`) | `Protocol 6.0` | `registry.terraform.io/josh-archer/seerr` |

### OpenTofu Configuration
```hcl
terraform {
  required_version = ">= 1.6.0"
  required_providers {
    seerr = {
      source  = "registry.opentofu.org/josh-archer/seerr"
      version = "~> 2.4"
    }
  }
}
```

### Terraform Configuration
```hcl
terraform {
  required_version = ">= 1.5.0"
  required_providers {
    seerr = {
      source  = "josh-archer/seerr"
      version = "~> 2.4"
    }
  }
}
```

Upgrading from 1.x crosses a major version; see the [stability and breaking-change policy](stability-and-breaking-changes.md).

---

## 🤖 Automated Upstream Compatibility Guardrails

To prevent silent schema drift and ensure continuous compatibility as upstream projects release new features:

1. **Scheduled OpenAPI Drift Detector (`.github/workflows/openapi-drift.yml`)**:
   - Runs every Monday at 04:00 UTC.
   - Compares the provider's local OpenAPI schema (`tools/openapi/seerr-api.yml`) against upstream `seerr-team/seerr/develop/seerr-api.yml`.
   - Automatically opens a categorized GitHub tracking issue whenever new endpoints or schema modifications are detected.

2. **Upstream Release Watcher (`.github/workflows/upstream-watch.yml`)**:
   - Runs daily at 06:00 UTC.
   - Compares Seerr and Overseerr releases with `.github/upstream-compatibility.json` while retaining Jellyseerr `v2.7.3` as the final legacy baseline.
   - Reopens tracking issue #314 when a release differs from the verified baseline and closes it once verified.

3. **OpenAPI Coverage Audit (`tools/openapi/coverage.go`)**:
   - Validates that 100% of applicable configuration, user management, and service endpoints are mapped to provider resources and data sources.
   - Generated matrix is tracked in [`docs/openapi-coverage.md`](../openapi-coverage.md).

4. **Multi-Version Integration Test Matrix (`.github/workflows/test.yml`)**:
   - Executes dialect-aware integration tests against pinned Seerr, Jellyseerr, and Overseerr containers on every pull request.
