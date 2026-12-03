#!/usr/bin/env bash
# Holds the gauntlet, make sonar and CI to keeping Sonar's report and reading repeated code from it.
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

echo "check-duplication:"

gauntlet="$REPO_ROOT/scripts/precommit-gauntlet.sh"
if grep -qF 'scripts/check-duplication' "$gauntlet" && ! grep -qF 'sonar-duplication-guard' "$gauntlet"; then
  pass "the gauntlet reads the kept report after make sonar"
else
  fail "the gauntlet reads the kept report after make sonar"
fi

scan="$REPO_ROOT/scripts/sonar-scan.sh"
if grep -qF 'scripts/sonar-scan.sh' "$REPO_ROOT/Makefile" \
  && grep -qF 'sonar.scanner.keepReport=true' "$scan" \
  && grep -qF 'sonar.working.directory=.scannerwork' "$scan"; then
  pass "make sonar keeps the report in the work tree"
else
  fail "make sonar keeps the report in the work tree"
fi

ci="$REPO_ROOT/.github/workflows/ci.yml"
sonar_job="$(awk '/^  sonarcloud:/ { in_job = 1; print; next } in_job && /^  [a-z][a-z0-9-]*:/ { exit } in_job { print }' "$ci")"
if grep -qF 'sonar.scanner.keepReport=true' <<<"$sonar_job" \
  && grep -qF 'sonar.working.directory=.scannerwork' <<<"$sonar_job" \
  && grep -qF 'scripts/check-duplication' <<<"$sonar_job"; then
  pass "the CI Sonar job keeps the report and reads it"
else
  fail "the CI Sonar job keeps the report and reads it"
fi

if git -C "$REPO_ROOT" grep -qE 'sonar-scanner-cli:latest' -- Makefile .github scripts ':!scripts/tests'; then
  fail "the scanner image is pinned, never latest"
else
  pass "the scanner image is pinned, never latest"
fi

for ignore in .gitignore .dockerignore; do
  if grep -qxF '.scannerwork/' "$REPO_ROOT/$ignore"; then
    pass "$ignore leaves the kept report out"
  else
    fail "$ignore leaves the kept report out"
  fi
done

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
