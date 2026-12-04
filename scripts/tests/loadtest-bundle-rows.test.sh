#!/usr/bin/env bash
# Holds every workflow that writes a bundle to reading its limits off it, from real profiles.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
WORKFLOW_DIR="$REPO_ROOT/.github/workflows"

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
assert_eq() {
  local name="$1" want="$2" got="$3"
  if [ "$want" = "$got" ]; then pass "$name"; else fail "$name (want=[$want] got=[$got])"; fi
}

echo "loadtest bundle rows:"

# judges WORKFLOW succeeds when the workflow, or one it calls however deep, reads its limits
# through scripts/perf-bundle-limits.sh.
judges() {
  local workflow="$1" seen="${2:-}" called
  grep -qE 'perf-bundle-limits\.sh' "$workflow" && return 0
  while IFS= read -r called; do
    [ -n "$called" ] && [ -f "$REPO_ROOT/$called" ] || continue
    grep -qxF -- "$called" <<<"$seen" && continue
    judges "$REPO_ROOT/$called" "$seen$called"$'\n' && return 0
  done < <(sed -n 's|^[[:space:]]*uses:[[:space:]]*\./\(\.github/workflows/[A-Za-z0-9_.-]*\)[[:space:]]*$|\1|p' "$workflow")
  return 1
}

# Profiles named by a workflow that reads its limits through scripts/perf-bundle-limits.sh, or
# that calls a workflow of this repository which does.
bundle_judged_profiles() {
  local workflow
  while IFS= read -r workflow; do
    [ -n "$workflow" ] || continue
    if judges "$workflow"; then
      grep -oE 'load/profiles/[a-z0-9-]+\.yaml' "$workflow" || true
    fi
  done < <(find "$WORKFLOW_DIR" -name '*.yml' | sort) | sort -u
}

# Workflows that write a bundle and have no browser-side export to join it to.
machine_side_workflows() {
  local workflow
  while IFS= read -r workflow; do
    grep -qE 'loadtest-summarize\.sh' "$workflow" && continue
    echo "$workflow"
  done < <(grep -rlE -- '-bundle=' "$WORKFLOW_DIR" 2>/dev/null || true)
}

swept=0
while IFS= read -r workflow; do
  [ -n "$workflow" ] || continue
  swept=$((swept + 1))
  if grep -qE 'perf-bundle-limits\.sh' "$workflow"; then
    pass "$(basename "$workflow") reads its limits off the run's own evidence"
  else
    fail "$(basename "$workflow") writes a bundle and reads no limit at all"
  fi
done < <(machine_side_workflows)

if [ "$swept" -ge 2 ]; then
  pass "reached $swept workflow(s) whose only output is a bundle"
else
  fail "reached only $swept such workflow(s) — the naming changed shape"
fi

profiles=0
while IFS= read -r relative; do
  [[ -n "$relative" ]] || continue
  if [[ -s "$REPO_ROOT/$relative" ]]; then
    profiles=$((profiles + 1))
  else
    fail "a workflow names $relative and there is no such profile"
  fi
done < <(bundle_judged_profiles)
if [[ "$profiles" -gt 0 ]]; then
  pass "every profile a bundle-judging workflow names exists ($profiles read)"
else
  fail "no bundle-judging workflow names a profile, so nothing was read"
fi

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
