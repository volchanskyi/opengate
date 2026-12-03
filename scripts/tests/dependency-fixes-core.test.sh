#!/usr/bin/env bash
# Holds the gauntlet and CI's security audit to running the dependency check over every reader.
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

echo "dependency-fixes core:"

# The gauntlet asks the check first once its prerequisites hold, and a refusal ends the run there.
gauntlet="$ROOT/scripts/precommit-gauntlet.sh"
gauntlet_text="$(cat "$gauntlet")"
prerequisites_at="$(grep -m1 -nF 'all prerequisites present' <<<"$gauntlet_text" | cut -d: -f1 || true)"
check_at="$(grep -m1 -nF 'python3 scripts/dependency-fixes' <<<"$gauntlet_text" | cut -d: -f1 || true)"
lints_at="$(grep -m1 -nF 'banner "Lints"' <<<"$gauntlet_text" | cut -d: -f1 || true)"
if [[ -n "$prerequisites_at" && -n "$check_at" && -n "$lints_at" ]] \
  && ((prerequisites_at < check_at && check_at < lints_at)) \
  && grep -qE '^[[:space:]]+exit 1$' <<<"$(sed -n "${check_at},${lints_at}p" "$gauntlet")"; then
  pass "the gauntlet runs the check before its first lint, and stops on a refusal"
else
  fail "the gauntlet must run the check after its prerequisites and exit on a refusal (lines: $prerequisites_at $check_at $lints_at)"
fi

# CI's security audit runs the same check, read as structure so a comment naming it is no step.
audit_steps="$(
  python3 - "$ROOT/.github/workflows/ci.yml" <<'PY'
import sys
import yaml
steps = yaml.safe_load(open(sys.argv[1]))["jobs"]["security-audit"]["steps"]
print("\n".join(step.get("run", "") for step in steps))
PY
)"
if grep -qE '^python3 scripts/dependency-fixes$' <<<"$audit_steps"; then
  pass "CI's security audit runs the check over every reader"
else
  fail "the security-audit job in ci.yml must run python3 scripts/dependency-fixes"
fi

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
