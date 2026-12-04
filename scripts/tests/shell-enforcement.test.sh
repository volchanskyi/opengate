#!/usr/bin/env bash
# Holds the gauntlet and CI to running the canonical shell check, the shell tests and pinned tools.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
GAUNTLET="$REPO_ROOT/scripts/precommit-gauntlet.sh"
CI_WORKFLOW="$REPO_ROOT/.github/workflows/ci.yml"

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

assert_file_contains() {
  local name="$1"
  local file="$2"
  local expected="$3"
  if grep -qF -- "$expected" "$file"; then
    pass "$name"
  else
    fail "$name"
  fi
}

echo "shell-enforcement:"

assert_file_contains \
  "gauntlet runs the canonical shell check" \
  "$GAUNTLET" \
  'run_check "shell-check" -- make shell-check'
assert_file_contains \
  "CI provisions pinned shell tools" \
  "$CI_WORKFLOW" \
  './.github/actions/setup-pinned-tools'
assert_file_contains \
  "the pinned-tools action runs the installer" \
  "$REPO_ROOT/.github/actions/setup-pinned-tools/action.yml" \
  'scripts/install-shell-tools.sh'
assert_file_contains \
  "CI runs the canonical shell check" \
  "$CI_WORKFLOW" \
  'make shell-check'
assert_file_contains \
  "CI runs the shell tests" \
  "$CI_WORKFLOW" \
  'make shell-test'
assert_file_contains \
  "actionlint receives an explicit pinned ShellCheck path" \
  "$CI_WORKFLOW" \
  '-shellcheck=/home/runner/.local/bin/shellcheck'

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
