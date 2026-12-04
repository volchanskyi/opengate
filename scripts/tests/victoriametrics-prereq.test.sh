#!/usr/bin/env bash
# Holds every VictoriaMetrics image to the Go harness's pin, and the gauntlet to one instance.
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
assert_eq() {
  local name="$1" want="$2" got="$3"
  if [[ -n "$want" && "$want" = "$got" ]]; then pass "$name"; else fail "$name (want=[$want] got=[$got])"; fi
}

echo "victoriametrics-prereq:"

GO_VM_IMAGE="$(grep -oE 'image = "victoriametrics/[^"]+"' "$ROOT/server/internal/testvm/testvm.go" | cut -d'"' -f2 || true)"
MK_VM_IMAGE="$(grep -oE 'victoriametrics/victoria-metrics:[^ \\]+' "$ROOT/Makefile" | head -1 || true)"
assert_eq "Makefile VictoriaMetrics image matches testvm's pin" "$GO_VM_IMAGE" "$MK_VM_IMAGE"
STACK_VM_IMAGE="$(grep -oE 'image: victoriametrics/victoria-metrics:[^ ]+' "$ROOT/deploy/docker-compose.test.yml" | cut -d' ' -f2 || true)"
assert_eq "the end-to-end stack's VictoriaMetrics image matches testvm's pin" "$GO_VM_IMAGE" "$STACK_VM_IMAGE"
MONITORING_VM_IMAGE="$(sed -n 's/^  image: docker\.io\/\(victoriametrics\/victoria-metrics:.*\)$/\1/p' "$ROOT/deploy/helm/monitoring/values.yaml")"
assert_eq "the monitoring store's image matches testvm's pin" "$GO_VM_IMAGE" "$MONITORING_VM_IMAGE"
STAGING_VM_IMAGE="$(sed -n 's/^  image: docker\.io\/\(victoriametrics\/victoria-metrics:.*\)$/\1/p' "$ROOT/deploy/helm/opengate/values.yaml")"
assert_eq "staging's store image matches testvm's pin" "$GO_VM_IMAGE" "$STAGING_VM_IMAGE"
if grep -qE '^victoriametrics-test-up:' "$ROOT/Makefile"; then
  pass "make victoriametrics-test-up exists for vm_ensure_up to call"
else
  fail "make victoriametrics-test-up is missing, so vm_ensure_up cannot start one"
fi

GAUNTLET="$ROOT/scripts/precommit-gauntlet.sh"
if grep -q "victoriametrics-prereq.sh" "$GAUNTLET" && grep -q "vm_ensure_up" "$GAUNTLET"; then
  pass "gauntlet sources the library and calls vm_ensure_up"
else
  fail "gauntlet does not gate on VictoriaMetrics, so each package starts its own container"
fi
if grep -q "export VICTORIAMETRICS_TEST_URL" "$GAUNTLET"; then
  pass "gauntlet exports VICTORIAMETRICS_TEST_URL so every package shares one instance"
else
  fail "gauntlet does not export VICTORIAMETRICS_TEST_URL, so packages each provision their own"
fi

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
