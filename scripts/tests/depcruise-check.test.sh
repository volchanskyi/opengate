#!/usr/bin/env bash
# Holds the gauntlet and CI's web-lint job to checking imports through scripts/depcruise-check.sh.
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

echo "depcruise-check:"

if grep -qF 'scripts/depcruise-check.sh' "$ROOT/scripts/precommit-gauntlet.sh" \
  && ! grep -qF 'depcruise src' "$ROOT/scripts/precommit-gauntlet.sh"; then
  pass "the gauntlet runs the script, and no depcruise of its own"
else
  fail "the gauntlet runs the script, and no depcruise of its own"
fi
web_lint="$(awk '/^  web-lint:/ { on = 1; next } on && /^  [A-Za-z0-9_-]+:[[:space:]]*$/ { on = 0 } on' \
  "$ROOT/.github/workflows/ci.yml")"
if [[ -z "$web_lint" ]]; then
  fail "CI's web-lint job was found"
elif grep -qF 'scripts/depcruise-check.sh' <<<"$web_lint" && ! grep -qF 'depcruise src' <<<"$web_lint"; then
  pass "CI's web-lint job runs the script, and no depcruise of its own"
else
  fail "CI's web-lint job runs the script, and no depcruise of its own"
fi

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
