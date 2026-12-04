#!/usr/bin/env bash
# Holds the images scripts/test-go.sh starts equal to the ones the Go test harness pins.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
PROVISION="$ROOT/scripts/test-go.sh"

PASS=0
FAIL=0
assert_eq() {
  local name="$1" want="$2" got="$3"
  if [[ -n "$want" && "$want" = "$got" ]]; then
    PASS=$((PASS + 1))
    printf '  ok   %s\n' "$name"
  else
    FAIL=$((FAIL + 1))
    printf '  FAIL %s (want=[%s] got=[%s])\n' "$name" "$want" "$got" >&2
  fi
}

echo "test-go-provision:"

GO_PG_IMAGE="$(grep -oE 'PostgresImage = "[^"]+"' "$ROOT/server/internal/testpg/testpg.go" | cut -d'"' -f2)"
SH_PG_IMAGE="$(grep -oE '^PG_IMAGE="[^"]+"' "$PROVISION" | cut -d'"' -f2)"
assert_eq "Postgres image pin matches testpg.PostgresImage" "$GO_PG_IMAGE" "$SH_PG_IMAGE"

GO_VM_IMAGE="$(grep -oE 'image = "victoriametrics/[^"]+"' "$ROOT/server/internal/testvm/testvm.go" | cut -d'"' -f2)"
SH_VM_IMAGE="$(grep -oE '^VM_IMAGE="[^"]+"' "$PROVISION" | cut -d'"' -f2)"
assert_eq "VictoriaMetrics image pin matches testvm's image" "$GO_VM_IMAGE" "$SH_VM_IMAGE"

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
