#!/usr/bin/env bash
# Holds load-test.yml to running k6 inside the staging cluster against the staging service.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
WORKFLOW="$(cd "$SCRIPT_DIR/../.." && pwd)/.github/workflows/load-test.yml"

PASS=0
FAIL=0
pass() {
  PASS=$((PASS + 1))
  printf '  ok   %s\n' "$1"
}
fail() {
  FAIL=$((FAIL + 1))
  printf '  FAIL %s\n' "$1" >&2
}

echo "loadtest-k6-incluster:"

if grep -qE 'port-forward' "$WORKFLOW"; then
  fail "load-test.yml tunnels to staging"
else
  pass "load-test.yml reaches staging without a tunnel"
fi
service_url="://\${RELEASE}-server:8080"
if grep -qF "LOADTEST_BASE_URL=http$service_url" "$WORKFLOW" \
  && ! grep -q '127\.0\.0\.1:18080' "$WORKFLOW"; then
  pass "k6 addresses the staging service from inside the cluster"
else
  fail "k6 addresses the staging service from inside the cluster"
fi
if grep -q 'loadtest-k6-incluster.sh' "$WORKFLOW"; then
  pass "load-test.yml drives k6 through the in-cluster shim"
else
  fail "load-test.yml drives k6 through the in-cluster shim"
fi

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
