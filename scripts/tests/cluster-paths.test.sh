#!/usr/bin/env bash
# Holds each chart row the cluster job installs to being a cluster row, and the deploy to asking.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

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

# shellcheck source=../lib/cluster-paths.sh
. "$ROOT/scripts/lib/cluster-paths.sh"

echo "cluster-paths:"

rows="$(cluster_rows)"
for row in TOOL_VERSION_INGRESS_NGINX_CHART TOOL_VERSION_CERT_MANAGER_CHART; do
  if grep -qxF "$row" <<<"$rows" && grep -qF "\$$row" "$ROOT/deploy/scripts/cluster-apply.sh" \
    "$ROOT/deploy/scripts/ingress-controller-apply.sh"; then
    pass "$row is a cluster row, and the cluster job installs what it pins"
  else
    fail "$row must be a cluster row that the cluster job reads"
  fi
done
if grep -qF 'cluster_rows_changed' "$ROOT/.github/workflows/cd.yml"; then
  pass "the deploy asks whether a cluster row changed"
else
  fail "the deploy must ask whether a cluster row changed"
fi

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
