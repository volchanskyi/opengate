#!/usr/bin/env bash
# Holds load-test.yml to starting and collecting the QUIC fleet through its in-cluster seam.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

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

echo "loadtest-quic-incluster:"

WORKFLOW="$REPO_ROOT/.github/workflows/load-test.yml"
quic_start_block="$(awk '
  /^[[:space:]]*- name: Start the QUIC fleet and hold it connected/ { found = 1; next }
  found && /^[[:space:]]*- name:/ { exit }
  found { print }
' "$WORKFLOW")"

if grep -q 'loadtest-quic-incluster.sh start' <<<"$quic_start_block"; then
  pass "the workflow launches the fleet through the seam"
else
  fail "the workflow must launch the fleet through scripts/loadtest-quic-incluster.sh"
fi

if grep -qE 'nohup|kubectl[^|]*exec' <<<"$quic_start_block"; then
  fail "the workflow still holds the fleet on a stream it owns"
else
  pass "the workflow holds no stream open for the fleet"
fi

if grep -qE '^[[:space:]]*sleep[[:space:]]' <<<"$quic_start_block"; then
  fail "the start step still waits by sleeping instead of by asking"
else
  pass "the start step proves the fleet is up rather than sleeping"
fi

fleet_wait_block="$(awk '
  /^[[:space:]]*- name: Wait for the QUIC fleet to finish/ { found = 1; next }
  found && /^[[:space:]]*- name:/ { exit }
  found { print }
' "$WORKFLOW")"
if grep -q 'loadtest-quic-incluster.sh collect' <<<"$fleet_wait_block" \
  && grep -q 'loadtest-quic-run.sh' <<<"$fleet_wait_block"; then
  pass "the verdict is collected through the seam and judged by the keep-or-discard rule"
else
  fail "the wait step must collect through the seam and judge with scripts/loadtest-quic-run.sh"
fi

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
