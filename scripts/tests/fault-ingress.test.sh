#!/usr/bin/env bash
# Holds the 504 fault template to a timeout change with no snippet, and the chart free of it.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
TEMPLATE="$REPO_ROOT/deploy/fault/ingress/edge-504-timeout.json"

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
assert_contains() {
  local name="$1" needle="$2" haystack="$3"
  if grep -qF "$needle" <<<"$haystack"; then pass "$name"; else fail "$name (missing [$needle])"; fi
}
assert_not_contains() {
  local name="$1" needle="$2" haystack="$3"
  if grep -qF "$needle" <<<"$haystack"; then fail "$name (unexpected [$needle])"; else pass "$name"; fi
}

echo "fault-ingress:"

marker_hits="$(grep -RIl 'fault\.opengate\.dev' "$REPO_ROOT/deploy/helm/opengate/templates" 2>/dev/null || true)"
assert_eq "no chart template embeds a fault-injection annotation" "" "$marker_hits"

template_body="$(cat "$TEMPLATE")"
if jq empty "$TEMPLATE" >/dev/null 2>&1; then
  pass "504 template is valid JSON"
else
  fail "504 template is valid JSON"
fi
assert_contains "504 template lowers proxy-read-timeout" "nginx.ingress.kubernetes.io/proxy-read-timeout" "$template_body"
assert_contains "504 template carries the fault marker" "fault.opengate.dev/scenario" "$template_body"
assert_not_contains "504 template uses no configuration-snippet" "configuration-snippet" "$template_body"
assert_not_contains "504 template uses no server-snippet" "server-snippet" "$template_body"

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
