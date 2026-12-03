#!/usr/bin/env bash
# Holds every workflow that writes cluster credentials to removing them as often as it writes them.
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

echo "oci-kube-teardown:"

setup_jobs="$(grep -rlF 'actions/oci-kube-setup' "$REPO_ROOT/.github/workflows" | sort)"
for wf in $setup_jobs; do
  setup_count="$(grep -cF 'actions/oci-kube-setup' "$wf")"
  teardown_count="$(grep -cF 'actions/oci-kube-teardown' "$wf")"
  if [[ "$setup_count" -eq "$teardown_count" ]]; then
    pass "$(basename "$wf") tears down every credential setup"
  else
    fail "$(basename "$wf") has $setup_count setup(s) but $teardown_count teardown(s)"
  fi
done

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
