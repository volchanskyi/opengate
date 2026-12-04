#!/usr/bin/env bash
# Holds the performance legs to bounding the technicians with the harness's allowance or their own.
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

echo "loadtest-generator-share:"

LEG_WORKFLOW="$REPO_ROOT/.github/workflows/perf-leg.yml"
SHAPES_WORKFLOW="$REPO_ROOT/.github/workflows/perf-shapes.yml"
# The leg's walk bounds the technicians with the harness's allowance, or gives them a slice of their
# own and hands the harness that slice to judge; a domain gives its breakpoint leg that slice.
pairing="$(
  python3 - "$LEG_WORKFLOW" <<'PY'
import re, sys, yaml
doc = yaml.safe_load(open(sys.argv[1], encoding="utf-8"))
share = re.compile(r'loadtest-generator-share\.sh ((?:--slice \S+ )?"\$\w+" "\$\w+") --')
for name, job in doc.get("jobs", {}).items():
    for step in job.get("steps") or []:
        run = str(step.get("run", ""))
        if "scripts/loadtest-k6-alongside.sh" not in run:
            continue
        allowances = share.findall(run)
        harness = [a for a in allowances if not a.startswith("--slice")]
        own = [a for a in allowances if a.startswith("--slice opengate-technicians.slice ")]
        if len(harness) >= 2 and len(set(harness)) == 1:
            print(f"{name} shared")
        else:
            print(f"{name} unbound {allowances}")
        if own:
            judged = ('-technician-cgroup="$TECHNICIAN_CGROUP"' in run
                      and "TECHNICIAN_CGROUP=opengate.slice/opengate-technicians.slice" in run)
            print(f"{name} own {'judged' if judged else 'unjudged'}")
PY
)"
if grep -qE ' (unbound|unjudged)' <<<"$pairing"; then
  fail "perf-leg.yml bounds the technicians with the harness's allowance or judges their own ($pairing)"
elif grep -qE ' shared$' <<<"$pairing" && grep -qE ' own judged$' <<<"$pairing"; then
  pass "perf-leg.yml bounds the technicians with the harness's allowance or judges their own"
else
  fail "perf-leg.yml holds no walk that shares one allowance and judges the technicians' own ($pairing)"
fi
if grep -qE "^[[:space:]]+technician-cpus:[[:space:]]+\\\$\\{\\{ matrix\.technician_cpus" "$SHAPES_WORKFLOW" \
  && grep -qE "^[[:space:]]+technician_cpus:[[:space:]]+'[0-9.]+'" "$SHAPES_WORKFLOW"; then
  pass "perf-shapes.yml gives a leg's technicians an allowance of their own"
else
  fail "perf-shapes.yml gives no leg's technicians an allowance of their own, so the judged slice runs nowhere"
fi

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
