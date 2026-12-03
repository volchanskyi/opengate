#!/usr/bin/env bash
# Holds every workflow that takes the staging claim to one holder name and a release that can fail.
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

echo "staging-lease:"

for wf in "$REPO_ROOT"/.github/workflows/*.yml; do
  grep -qF 'staging-lease.sh' "$wf" || continue
  name="$(basename "$wf")"

  if grep -qE '^ +STAGING_LEASE_HOLDER:' "$wf"; then
    pass "$name names its lease holder once"
  else
    fail "$name calls the lease without naming a holder its steps can share"
  fi

  inline="$(grep -c -E 'staging-lease\.sh (acquire|release) "[^$]' "$wf" || true)"
  if [ "$inline" -eq 0 ]; then
    pass "$name takes and releases the claim under the same identity"
  else
    fail "$name writes the holder out at $inline call site(s) instead of reading the shared one"
  fi

  releases="$(grep -c -E 'staging-lease\.sh release' "$wf" || true)"
  swallowed="$(grep -c -E 'staging-lease\.sh release[^#]*\|\|' "$wf" || true)"
  if [ "$releases" -eq 0 ]; then
    fail "$name calls the lease and never releases it"
  elif [ "$swallowed" -eq 0 ]; then
    pass "$name lets a claim lost mid-run fail its release"
  else
    fail "$name throws away the release's status at $swallowed call site(s), so a claim lost mid-run reads green"
  fi
done

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
