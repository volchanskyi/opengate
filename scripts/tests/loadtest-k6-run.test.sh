#!/usr/bin/env bash
# Holds load-test.yml to running every k6 scenario through scripts/loadtest-k6-run.sh, together.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
WORKFLOW="$REPO_ROOT/.github/workflows/load-test.yml"
# shellcheck source=scripts/lib/loadtest-profile.sh
. "$REPO_ROOT/scripts/lib/loadtest-profile.sh"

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
assert_eq() {
  local name="$1" want="$2" got="$3"
  if [[ "$want" = "$got" ]]; then pass "$name"; else fail "$name (want=[$want] got=[$got])"; fi
}

echo "loadtest-k6-run:"

direct="$(grep -cE '^\s+/tmp/k6 run' "$WORKFLOW" || true)"
assert_eq "load-test.yml invokes k6 only through the runner" "0" "$direct"
wrapped="$(grep -cE 'scripts/loadtest-k6-run\.sh' "$WORKFLOW" || true)"
assert_eq "load-test.yml invokes the runner" "1" "$wrapped"
if grep -qE 'for scenario in api-baseline concurrent-agents relay-throughput' "$WORKFLOW"; then
  pass "load-test.yml drives all three scenarios through the runner, together"
else
  fail "load-test.yml drives all three scenarios through the runner, together"
fi

# Breakpoint's technicians are judged over its recovery, the phase its profile marks measured.
BREAKPOINT_WALK="$(profile_phases "$REPO_ROOT/load/profiles/breakpoint.yaml")"
assert_eq "breakpoint measures its recovery" "recovery" \
  "$(jq -r '[.[] | select(.measured) | .name] | join(" ")' <<<"$BREAKPOINT_WALK")"

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
