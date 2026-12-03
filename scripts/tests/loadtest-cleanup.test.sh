#!/usr/bin/env bash
# Holds load-test.yml to removing what each run created.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
WORKFLOW="$(cd "$SCRIPT_DIR/../.." && pwd)/.github/workflows/load-test.yml"

echo "loadtest-cleanup:"

if grep -qF 'loadtest-cleanup.sh' "$WORKFLOW"; then
  printf '  ok   the workflow runs the cleanup\n'
  exit 0
fi
printf '  FAIL the workflow runs the cleanup\n' >&2
exit 1
