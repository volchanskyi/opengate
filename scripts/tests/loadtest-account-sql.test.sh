#!/usr/bin/env bash
# Holds the load-test account's seeding to one shared, repeatable SQL file the chart hook reads.
# Run: ./scripts/tests/loadtest-account-sql.test.sh

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
SQL_FILE="$REPO_ROOT/deploy/helm/opengate/files/loadtest-account.sql"
HOOK="$REPO_ROOT/deploy/helm/opengate/templates/loadtest-service-account-job.yaml"

PASS=0
FAIL=0
FAILURES=()

pass() {
  PASS=$((PASS + 1))
  printf '  ok   %s\n' "$1"
}

fail() {
  FAIL=$((FAIL + 1))
  FAILURES+=("$1")
  printf '  FAIL %s\n' "$1" >&2
}

assert_contains() {
  local name="$1" haystack="$2" needle="$3"
  if grep -qF -- "$needle" <<<"$haystack"; then
    pass "$name"
  else
    fail "$name"
  fi
}

echo "loadtest-account-sql:"

if [ ! -f "$SQL_FILE" ]; then
  fail "the seeding SQL has a file of its own"
  printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
  exit 1
fi
pass "the seeding SQL has a file of its own"

if grep -qF '.Files.Get "files/loadtest-account.sql"' "$HOOK"; then
  pass "the chart hook reads the shared file"
else
  fail "the chart hook does not read the shared file, so its copy drifts"
fi

if grep -qiE 'INSERT[[:space:]]+INTO' "$HOOK"; then
  fail "the chart hook still carries its own INSERT — the copy it replaced is back"
else
  pass "the chart hook carries no INSERT of its own"
fi

for clause in "ON CONFLICT (email) DO UPDATE" "ON CONFLICT DO NOTHING"; do
  assert_contains "seeding is repeatable ($clause)" "$(cat "$SQL_FILE")" "$clause"
done

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
if [ "$FAIL" -gt 0 ]; then
  printf 'Failures:\n' >&2
  for f in "${FAILURES[@]}"; do printf '  - %s\n' "$f" >&2; done
  exit 1
fi
