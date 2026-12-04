#!/usr/bin/env bash
# Holds benchmark.yml to picking the anchor through scripts/benchmark-anchor.sh, with its own input.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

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

echo "benchmark-anchor:"

# The workflow is read as structure: every step that picks the anchor asks the script, and hands
# it the dispatch input through its own env.
WORKFLOW="$SCRIPT_DIR/../../.github/workflows/benchmark.yml"
got="$(
  python3 - "$WORKFLOW" <<'PY'
import sys, yaml
doc = yaml.safe_load(open(sys.argv[1]))
dispatch = (doc.get(True) or doc.get("on"))["workflow_dispatch"]["inputs"]
anchor = dispatch.get("anchor") or {}
print("input", anchor.get("type"), anchor.get("required"))
for job in doc["jobs"].values():
    for step in job.get("steps", []):
        run = step.get("run", "")
        if ".anchor" not in run and "benchmark-anchor.sh anchor" not in run:
            continue
        env = (step.get("env") or {}).get("BENCHMARK_ANCHOR")
        asks = "benchmark-anchor.sh anchor benchmarks/baseline.json" in run
        print("step", step.get("name"), asks, env)
PY
)"
assert_eq "the run by hand takes an optional anchor and both steps ask the script with it" \
  "input string False
step Check out the anchor beside tonight's commit True \${{ inputs.anchor }}
step Judge both languages against the anchor True \${{ inputs.anchor }}" "$got"

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
