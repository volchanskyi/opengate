#!/usr/bin/env bash
# Holds CI to listing each Go test stream's failures into the job log.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CI="$(cd "$SCRIPT_DIR/../.." && pwd)/.github/workflows/ci.yml"

echo "go-test-failures:"

failed=0
for results in unit-results.json integration-results.json; do
  if grep -qE "scripts/go-test-failures\.sh \"?$results\"?" "$CI"; then
    printf '  ok   ci.yml lists the failures in %s into the job log\n' "$results"
  else
    printf '  FAIL ci.yml must run scripts/go-test-failures.sh on %s\n' "$results" >&2
    failed=1
  fi
done
exit "$failed"
