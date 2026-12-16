#!/usr/bin/env bash
set -euo pipefail

repo_root="$(git rev-parse --show-toplevel)"
script="${repo_root}/scripts/verify-terraform-registry.sh"
test_root="$(mktemp -d)"
server_pid=""

cleanup() {
  if [[ -n "${server_pid}" ]]; then
    kill "${server_pid}" >/dev/null 2>&1 || true
    wait "${server_pid}" >/dev/null 2>&1 || true
  fi
  rm -rf "${test_root}"
}
trap cleanup EXIT

port_file="${test_root}/port"
mode_file="${test_root}/mode"
count_file="${test_root}/count"
printf 'present' > "${mode_file}"
printf '0' > "${count_file}"

python3 - "${port_file}" "${mode_file}" "${count_file}" <<'PY' &
import http.server
import pathlib
import socketserver
import sys

port_file = pathlib.Path(sys.argv[1])
mode_file = pathlib.Path(sys.argv[2])
count_file = pathlib.Path(sys.argv[3])


class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, format, *args):
        pass

    def do_GET(self):
        if self.path != "/v1/providers/josh-archer/seerr/versions":
            self.send_response(404)
            self.end_headers()
            return

        count = int(count_file.read_text(encoding="utf-8").strip()) + 1
        count_file.write_text(str(count), encoding="utf-8")
        mode = mode_file.read_text(encoding="utf-8").strip()

        if mode == "present":
            body = b'{"versions":[{"version":"2.4.11"},{"version":"2.4.14"}]}'
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.end_headers()
            self.wfile.write(body)
        elif mode == "eventual":
            if count < 2:
                body = b'{"versions":[{"version":"2.4.11"}]}'
            else:
                body = b'{"versions":[{"version":"2.4.11"},{"version":"2.4.14"}]}'
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.end_headers()
            self.wfile.write(body)
        elif mode == "missing":
            body = b'{"versions":[{"version":"2.4.11"}]}'
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.end_headers()
            self.wfile.write(body)
        elif mode == "substring":
            body = b'{"versions":[{"version":"2.4.11"},{"version":"2.4.140"}]}'
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.end_headers()
            self.wfile.write(body)
        elif mode == "http500":
            self.send_response(500)
            self.end_headers()
            self.wfile.write(b"internal error")
        elif mode == "badjson":
            self.send_response(200)
            self.send_header("Content-Type", "text/html")
            self.end_headers()
            self.wfile.write(b"<html>not json</html>")
        elif mode == "badshape":
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.end_headers()
            self.wfile.write(b'{"errors":["unexpected"]}')
        else:
            self.send_response(500)
            self.end_headers()


class ReusableServer(socketserver.TCPServer):
    allow_reuse_address = True


with ReusableServer(("127.0.0.1", 0), Handler) as httpd:
    port_file.write_text(str(httpd.server_address[1]), encoding="utf-8")
    httpd.serve_forever()
PY
server_pid=$!

for _ in $(seq 1 50); do
  [[ -s "${port_file}" ]] && break
  sleep 0.1
done
port="$(cat "${port_file}")"
base_url="http://127.0.0.1:${port}"

run_verify() {
  env \
    GITHUB_REPOSITORY="Josh-Archer/terraform-provider-seerr" \
    RELEASE_TAG="${RELEASE_TAG:-v2.4.14}" \
    TERRAFORM_REGISTRY_BASE_URL="${TERRAFORM_REGISTRY_BASE_URL:-${base_url}}" \
    TERRAFORM_REGISTRY_TIMEOUT_SECONDS="${TERRAFORM_REGISTRY_TIMEOUT_SECONDS:-1}" \
    TERRAFORM_REGISTRY_POLL_INTERVAL_SECONDS="${TERRAFORM_REGISTRY_POLL_INTERVAL_SECONDS:-1}" \
    bash "${script}"
}

# 1. Version already present in compact JSON -> exit 0
printf 'present' > "${mode_file}"
printf '0' > "${count_file}"
run_verify >"${test_root}/present.out" 2>&1
grep -Fq "has indexed josh-archer/seerr 2.4.14" "${test_root}/present.out"
echo "PASS version present succeeds"

# 2. Version appears on 2nd poll (simulating index lag) -> exit 0
printf 'eventual' > "${mode_file}"
printf '0' > "${count_file}"
TERRAFORM_REGISTRY_TIMEOUT_SECONDS=3 TERRAFORM_REGISTRY_POLL_INTERVAL_SECONDS=1 \
  run_verify >"${test_root}/eventual.out" 2>&1
grep -Fq "attempt 2" "${test_root}/eventual.out"
echo "PASS version appearing on retry succeeds"

# 3. Version never appears -> exit 1 with owner resync guidance and no-delete warning
printf 'missing' > "${mode_file}"
printf '0' > "${count_file}"
if TERRAFORM_REGISTRY_TIMEOUT_SECONDS=0 run_verify >"${test_root}/missing.out" 2>"${test_root}/missing.err"; then
  echo "FAIL missing version must fail" >&2
  exit 1
fi
grep -Fq "was not indexed by registry.terraform.io" "${test_root}/missing.err"
grep -Fq "Do NOT delete the git tag or GitHub release" "${test_root}/missing.err"
grep -Fq "docs/release-gates.md" "${test_root}/missing.err"
echo "PASS missing version fails loudly with resync runbook"

# 4. Substring version trap (2.4.14 must not match 2.4.140) -> exit 1
printf 'substring' > "${mode_file}"
printf '0' > "${count_file}"
if TERRAFORM_REGISTRY_TIMEOUT_SECONDS=0 run_verify >"${test_root}/sub.out" 2>"${test_root}/sub.err"; then
  echo "FAIL substring version must not match" >&2
  exit 1
fi
grep -Fq "was not indexed by registry.terraform.io" "${test_root}/sub.err"
echo "PASS exact version matching rejects substring match"

# 5. Registry HTTP 500 -> exit 1 (never treat error as success)
printf 'http500' > "${mode_file}"
printf '0' > "${count_file}"
if TERRAFORM_REGISTRY_TIMEOUT_SECONDS=0 run_verify >"${test_root}/http500.out" 2>"${test_root}/http500.err"; then
  echo "FAIL HTTP 500 must fail" >&2
  exit 1
fi
grep -Fq "Treating an unreachable or invalid registry response as failure" "${test_root}/http500.err"
echo "PASS HTTP 500 fails closed"

# 6. Registry invalid JSON -> exit 1
printf 'badjson' > "${mode_file}"
printf '0' > "${count_file}"
if TERRAFORM_REGISTRY_TIMEOUT_SECONDS=0 run_verify >"${test_root}/badjson.out" 2>"${test_root}/badjson.err"; then
  echo "FAIL invalid JSON must fail" >&2
  exit 1
fi
grep -Fq "state=invalid_response" "${test_root}/badjson.err"
echo "PASS invalid JSON fails closed"

# 7. Registry JSON missing .versions array -> exit 1
printf 'badshape' > "${mode_file}"
printf '0' > "${count_file}"
if TERRAFORM_REGISTRY_TIMEOUT_SECONDS=0 run_verify >"${test_root}/badshape.out" 2>"${test_root}/badshape.err"; then
  echo "FAIL malformed versions payload must fail" >&2
  exit 1
fi
grep -Fq "state=invalid_response" "${test_root}/badshape.err"
echo "PASS missing versions array fails closed"

# 8. Unreachable registry (closed local port) -> exit 1 (never treat unreachable as success)
dead_port="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); p=s.getsockname()[1]; s.close(); print(p)')"
if TERRAFORM_REGISTRY_BASE_URL="http://127.0.0.1:${dead_port}" \
   TERRAFORM_REGISTRY_TIMEOUT_SECONDS=0 \
   run_verify >"${test_root}/dead.out" 2>"${test_root}/dead.err"; then
  echo "FAIL unreachable registry must fail" >&2
  exit 1
fi
grep -Fq "state=unreachable" "${test_root}/dead.err"
echo "PASS unreachable registry fails closed"

# 9. Prerelease tag skipped cleanly -> exit 0 (even when registry is unreachable)
RELEASE_TAG="v2.4.15-rc.1" \
  TERRAFORM_REGISTRY_BASE_URL="http://127.0.0.1:${dead_port}" \
  TERRAFORM_REGISTRY_TIMEOUT_SECONDS=0 \
  run_verify >"${test_root}/pre.out" 2>&1
grep -Fq "Skipping HashiCorp Terraform Registry check for prerelease v2.4.15-rc.1" "${test_root}/pre.out"
echo "PASS prerelease tag skipped cleanly"
