#!/usr/bin/env bash
# Holds the gauntlet and CI's security audit to scanning through scripts/govulncheck-scan.sh alone.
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

echo "govulncheck-scan:"

if grep -qF 'scripts/govulncheck-scan.sh' "$ROOT/scripts/precommit-gauntlet.sh"; then
  pass "the gauntlet runs the script"
else
  fail "the gauntlet runs the script"
fi
security_audit="$(awk '/^  security-audit:/ { on = 1; next } on && /^  [A-Za-z0-9_-]+:[[:space:]]*$/ { on = 0 } on' "$ROOT/.github/workflows/ci.yml")"
if [[ -z "$security_audit" ]]; then
  fail "CI's security-audit job was found"
elif grep -qF 'scripts/govulncheck-scan.sh' <<<"$security_audit" \
  && ! grep -qE '(^|[^A-Za-z0-9_-])govulncheck \./\.\.\.' <<<"$security_audit"; then
  pass "CI's security audit runs the script, and no scan of its own"
else
  fail "CI's security audit runs the script, and no scan of its own"
fi

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
