#!/usr/bin/env bash
# Holds perf-scaling.yml to reading its own sweep through scripts/perf-scaling-curve.sh.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
WORKFLOW="$(cd "$SCRIPT_DIR/../.." && pwd)/.github/workflows/perf-scaling.yml"

echo "perf-scaling-curve:"

if grep -qF 'perf-scaling-curve.sh' "$WORKFLOW"; then
  printf '  ok   perf-scaling.yml reads its own sweep\n'
  exit 0
fi
printf '  FAIL perf-scaling.yml reads its own sweep\n' >&2
exit 1
