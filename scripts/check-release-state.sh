#!/usr/bin/env bash
# Inspect whether a GitHub Release is already published with the required
# Terraform/OpenTofu registry assets.
#
# Environment:
#   GITHUB_REPOSITORY      - owner/repo (required)
#   RELEASE_TAG            - exact tag name, e.g. v2.4.14 (required)
#   REQUIRE_SIGNED_RELEASE - "true" (default for stable tags) or "false"
#   GITHUB_OUTPUT          - optional Actions output file; receives published=true|false
#
# Output:
#   Prints "published=true" or "published=false" on stdout (and appends to
#   GITHUB_OUTPUT when set). Fails closed (exit 1) on GitHub API errors other
#   than HTTP 404 so missing releases are never confused with API outages.
set -euo pipefail

repository="${GITHUB_REPOSITORY:?GITHUB_REPOSITORY must be set}"
release_tag="${RELEASE_TAG:?RELEASE_TAG must be set}"

semver_pattern='^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$'
stable_pattern='^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'

if [[ ! "${release_tag}" =~ ${semver_pattern} ]]; then
  echo "Invalid release tag: ${release_tag}" >&2
  exit 1
fi

is_stable="false"
if [[ "${release_tag}" =~ ${stable_pattern} ]]; then
  is_stable="true"
fi

require_signed="${REQUIRE_SIGNED_RELEASE:-${is_stable}}"
version="${release_tag#v}"

emit_result() {
  local published="$1"
  if [[ -n "${GITHUB_OUTPUT:-}" ]]; then
    printf 'published=%s\n' "${published}" >> "${GITHUB_OUTPUT}"
  fi
  printf 'published=%s\n' "${published}"
}

if ! response="$(gh api "repos/${repository}/releases/tags/${release_tag}" \
  --jq '{draft: .draft, assets: [.assets[].name]}' 2>&1)"; then
  if [[ "${response}" == *"(HTTP 404)"* ]]; then
    echo "Release ${release_tag} does not exist yet; proceeding with build." >&2
    emit_result "false"
    exit 0
  fi
  echo "Unable to inspect GitHub Release ${release_tag}: ${response}" >&2
  exit 1
fi

is_draft="$(printf '%s' "${response}" | jq -r '.draft')"
has_sums="$(printf '%s' "${response}" | jq -r --arg v "${version}" 'any(.assets[]; endswith("_" + $v + "_SHA256SUMS"))')"
has_sig="$(printf '%s' "${response}" | jq -r --arg v "${version}" 'any(.assets[]; endswith("_" + $v + "_SHA256SUMS.sig"))')"
has_manifest="$(printf '%s' "${response}" | jq -r --arg v "${version}" 'any(.assets[]; endswith("_" + $v + "_manifest.json"))')"

if [[ "${is_draft}" == "false" && "${has_sums}" == "true" && "${has_manifest}" == "true" ]] && \
   [[ "${require_signed}" != "true" || "${has_sig}" == "true" ]]; then
  echo "Release ${release_tag} is already published with complete registry assets (sums=${has_sums}, sig=${has_sig}, manifest=${has_manifest})." >&2
  emit_result "true"
  exit 0
fi

echo "Release ${release_tag} needs artifact publication (draft=${is_draft}, sums=${has_sums}, sig=${has_sig}, manifest=${has_manifest}, require_signed=${require_signed}); proceeding without deleting tag or release." >&2
emit_result "false"
