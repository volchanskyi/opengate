#!/usr/bin/env bash
# Holds every scenario load-test.yml runs to a workload the trend files it under.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
SUMMARIZE="$REPO_ROOT/scripts/loadtest-summarize.sh"
# shellcheck source=../loadtest-summarize.sh
source "$SUMMARIZE"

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

echo "loadtest-summarize:"

workflow_scenarios="$(
  sed -nE 's/^[[:space:]]*for scenario in ([a-z0-9 -]+); do[[:space:]]*$/\1/p' "$REPO_ROOT/.github/workflows/load-test.yml" \
    | tr ' ' '\n' | grep -v '^$' | sort -u || true
)"
if [[ -n "$workflow_scenarios" ]]; then
  pass "read $(wc -l <<<"$workflow_scenarios") scenarios from the load-test workflow"
else
  fail "read no scenarios from the load-test workflow's for scenario in list"
fi
while IFS= read -r scenario; do
  [[ -n "$scenario" ]] || continue
  if workload_name "$scenario" >/dev/null 2>&1; then
    pass "workload declared for $scenario"
  else
    fail "no workload declared for $scenario, so it cannot enter the trend"
  fi
done <<<"$workflow_scenarios"$'\n'quic-agents

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
