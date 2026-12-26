#!/usr/bin/env bash
set -euo pipefail

repo_root="$(git rev-parse --show-toplevel)"
script="${repo_root}/scripts/check-release-state.sh"
test_root="$(mktemp -d)"
trap 'rm -rf "${test_root}"' EXIT

fake_bin="${test_root}/bin"
mkdir -p "${fake_bin}"

cat > "${fake_bin}/gh" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail

if [[ "${1:-}" != "api" ]]; then
  echo "unexpected gh subcommand: ${1:-}" >&2
  exit 2
fi

case "${MOCK_GH_MODE:-}" in
  404)
    echo "gh: Not Found (HTTP 404)" >&2
    exit 1
    ;;
  500)
    echo "gh: Internal Server Error (HTTP 500)" >&2
    exit 1
    ;;
  json)
    printf '%s\n' "${MOCK_GH_JSON}"
    exit 0
    ;;
  *)
    echo "unknown MOCK_GH_MODE: ${MOCK_GH_MODE:-}" >&2
    exit 2
    ;;
esac
EOF
chmod +x "${fake_bin}/gh"

run_check() {
  env \
    PATH="${fake_bin}:${PATH}" \
    GITHUB_REPOSITORY="${GITHUB_REPOSITORY:-Josh-Archer/terraform-provider-seerr}" \
    RELEASE_TAG="${RELEASE_TAG:-v2.4.14}" \
    REQUIRE_SIGNED_RELEASE="${REQUIRE_SIGNED_RELEASE:-}" \
    GITHUB_OUTPUT="${GITHUB_OUTPUT:-}" \
    MOCK_GH_MODE="${MOCK_GH_MODE:-}" \
    MOCK_GH_JSON="${MOCK_GH_JSON:-}" \
    bash "${script}"
}

assert_eq() {
  local name="$1"
  local expected="$2"
  local actual="$3"
  if [[ "${actual}" != "${expected}" ]]; then
    echo "FAIL ${name}: expected '${expected}', got '${actual}'" >&2
    exit 1
  fi
  echo "PASS ${name}"
}

# 1. Complete signed stable release -> published=true
gh_output="${test_root}/out1"
output="$(
  GITHUB_OUTPUT="${gh_output}" \
  MOCK_GH_MODE=json \
  MOCK_GH_JSON='{"draft":false,"assets":["terraform-provider-seerr_2.4.14_linux_amd64.zip","terraform-provider-seerr_2.4.14_SHA256SUMS","terraform-provider-seerr_2.4.14_SHA256SUMS.sig","terraform-provider-seerr_2.4.14_manifest.json"]}' \
  run_check 2>/dev/null
)"
assert_eq "complete signed stable release stdout" "published=true" "${output}"
assert_eq "complete signed stable release GITHUB_OUTPUT" "published=true" "$(cat "${gh_output}")"

# 2. Published stable release missing .sig -> published=false (recoverable without deleting release)
output="$(
  MOCK_GH_MODE=json \
  MOCK_GH_JSON='{"draft":false,"assets":["terraform-provider-seerr_2.4.14_linux_amd64.zip","terraform-provider-seerr_2.4.14_SHA256SUMS","terraform-provider-seerr_2.4.14_manifest.json"]}' \
  run_check 2>/dev/null
)"
assert_eq "stable release missing signature is not published" "published=false" "${output}"

# 3. Published stable release missing manifest.json -> published=false
output="$(
  MOCK_GH_MODE=json \
  MOCK_GH_JSON='{"draft":false,"assets":["terraform-provider-seerr_2.4.14_SHA256SUMS","terraform-provider-seerr_2.4.14_SHA256SUMS.sig"]}' \
  run_check 2>/dev/null
)"
assert_eq "stable release missing manifest is not published" "published=false" "${output}"

# 4. Published stable release missing SHA256SUMS -> published=false
output="$(
  MOCK_GH_MODE=json \
  MOCK_GH_JSON='{"draft":false,"assets":["terraform-provider-seerr_2.4.14_SHA256SUMS.sig","terraform-provider-seerr_2.4.14_manifest.json"]}' \
  run_check 2>/dev/null
)"
assert_eq "stable release missing checksums is not published" "published=false" "${output}"

# 5. Draft release with all assets -> published=false
output="$(
  MOCK_GH_MODE=json \
  MOCK_GH_JSON='{"draft":true,"assets":["terraform-provider-seerr_2.4.14_SHA256SUMS","terraform-provider-seerr_2.4.14_SHA256SUMS.sig","terraform-provider-seerr_2.4.14_manifest.json"]}' \
  run_check 2>/dev/null
)"
assert_eq "draft release is not published" "published=false" "${output}"

# 6. Missing release (HTTP 404) -> published=false
output="$(MOCK_GH_MODE=404 run_check 2>/dev/null)"
assert_eq "404 release is not published" "published=false" "${output}"

# 7. Unsigned fork release when REQUIRE_SIGNED_RELEASE=false -> published=true
output="$(
  REQUIRE_SIGNED_RELEASE=false \
  MOCK_GH_MODE=json \
  MOCK_GH_JSON='{"draft":false,"assets":["terraform-provider-seerr_2.4.14_SHA256SUMS","terraform-provider-seerr_2.4.14_manifest.json"]}' \
  run_check 2>/dev/null
)"
assert_eq "unsigned fork release accepted when signing not required" "published=true" "${output}"

# 8. GitHub API 500 error -> fails closed
if MOCK_GH_MODE=500 run_check >"${test_root}/err500.out" 2>"${test_root}/err500.err"; then
  echo "FAIL API 500 fails closed: command succeeded unexpectedly" >&2
  exit 1
fi
grep -Fq "HTTP 500" "${test_root}/err500.err"
echo "PASS API 500 fails closed"

# 9. Invalid tag -> fails closed
if RELEASE_TAG="not-a-tag" MOCK_GH_MODE=404 run_check >"${test_root}/invalid.out" 2>"${test_root}/invalid.err"; then
  echo "FAIL invalid tag: command succeeded unexpectedly" >&2
  exit 1
fi
grep -Fq "Invalid release tag" "${test_root}/invalid.err"
echo "PASS invalid tag rejected"
