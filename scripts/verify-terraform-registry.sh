#!/usr/bin/env bash
# Verify that a signed stable provider release is indexed on registry.terraform.io.
#
# Environment:
#   GITHUB_REPOSITORY                        - owner/repo (required)
#   RELEASE_TAG                              - exact tag name, e.g. v2.4.14 (required)
#   TERRAFORM_REGISTRY_BASE_URL              - default https://registry.terraform.io
#   TERRAFORM_REGISTRY_TIMEOUT_SECONDS       - default 1200 (20 minutes)
#   TERRAFORM_REGISTRY_POLL_INTERVAL_SECONDS - default 30
#
# Exit codes:
#   0 - prerelease tag (not indexed by HashiCorp registry), or stable version is indexed
#   1 - invalid input, version never appeared before timeout, or registry was unreachable/invalid
set -euo pipefail

repository="${GITHUB_REPOSITORY:?GITHUB_REPOSITORY must be set}"
release_tag="${RELEASE_TAG:?RELEASE_TAG must be set}"
base_url="${TERRAFORM_REGISTRY_BASE_URL:-https://registry.terraform.io}"
timeout_seconds="${TERRAFORM_REGISTRY_TIMEOUT_SECONDS:-1200}"
poll_interval="${TERRAFORM_REGISTRY_POLL_INTERVAL_SECONDS:-30}"

semver_pattern='^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$'
stable_pattern='^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'

if [[ ! "${release_tag}" =~ ${semver_pattern} ]]; then
  echo "::error::Invalid release tag: ${release_tag}" >&2
  exit 1
fi

if [[ ! "${release_tag}" =~ ${stable_pattern} ]]; then
  echo "Skipping HashiCorp Terraform Registry check for prerelease ${release_tag}."
  exit 0
fi

if [[ ! "${timeout_seconds}" =~ ^[0-9]+$ ]] || [[ ! "${poll_interval}" =~ ^[0-9]+$ ]]; then
  echo "::error::Timeout and poll interval must be non-negative integers." >&2
  exit 1
fi

owner="${repository%%/*}"
repo_name="${repository#*/}"
owner_lower="${owner,,}"
provider_name="${repo_name#terraform-provider-}"
version="${release_tag#v}"
versions_url="${base_url%/}/v1/providers/${owner_lower}/${provider_name}/versions"
provider_ui_url="https://registry.terraform.io/providers/${owner_lower}/${provider_name}"

echo "Verifying HashiCorp Terraform Registry indexing for ${owner_lower}/${provider_name} ${version} (${versions_url})..."

start_seconds="${SECONDS}"
deadline=$((start_seconds + timeout_seconds))
attempt=0
last_state="unreachable"
last_detail="no response received"

while true; do
  attempt=$((attempt + 1))
  elapsed=$((SECONDS - start_seconds))

  if response="$(curl -fsSL --connect-timeout 15 --max-time 30 "${versions_url}" 2>&1)"; then
    if printf '%s' "${response}" | jq -e '(.versions | type) == "array"' >/dev/null 2>&1; then
      if printf '%s' "${response}" | jq -e --arg v "${version}" 'any(.versions[]; .version == $v)' >/dev/null 2>&1; then
        echo "HashiCorp Terraform Registry has indexed ${owner_lower}/${provider_name} ${version} (attempt ${attempt}, ${elapsed}s elapsed)."
        exit 0
      fi
      latest_indexed="$(printf '%s' "${response}" | jq -r '.versions[].version' | sort -V | tail -n 1)"
      latest_indexed="${latest_indexed:-none}"
      last_state="missing"
      last_detail="version ${version} not listed in ${versions_url} (highest listed version: ${latest_indexed})"
      echo "Waiting for HashiCorp Terraform Registry to index ${version}... (attempt ${attempt}, ${elapsed}s elapsed)"
    else
      last_state="invalid_response"
      last_detail="registry returned non-JSON or missing .versions array"
      echo "HashiCorp Terraform Registry returned an invalid response (attempt ${attempt}, ${elapsed}s elapsed)." >&2
    fi
  else
    last_state="unreachable"
    last_detail="${response}"
    echo "HashiCorp Terraform Registry request failed (attempt ${attempt}, ${elapsed}s elapsed): ${response}" >&2
  fi

  if (( SECONDS >= deadline )); then
    break
  fi

  remaining=$((deadline - SECONDS))
  sleep_for="${poll_interval}"
  if (( remaining < sleep_for )); then
    sleep_for="${remaining}"
  fi
  if (( sleep_for > 0 )); then
    sleep "${sleep_for}"
  fi
done

if [[ "${last_state}" == "missing" ]]; then
  echo "::error::Signed stable release ${release_tag} was not indexed by registry.terraform.io within ${timeout_seconds}s (${last_detail}). Trigger an owner resync at ${provider_ui_url} (Manage -> Resync) or redeliver the GitHub 'release: published' webhook event, then re-run Registry Install Check. Do NOT delete the git tag or GitHub release. See docs/release-gates.md." >&2
else
  echo "::error::Unable to verify ${release_tag} on registry.terraform.io within ${timeout_seconds}s (state=${last_state}: ${last_detail}). Treating an unreachable or invalid registry response as failure; see docs/release-gates.md." >&2
fi
exit 1
