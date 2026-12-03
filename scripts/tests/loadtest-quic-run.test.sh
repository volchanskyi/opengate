#!/usr/bin/env bash
# Holds load-test.yml to running the QUIC harness through scripts/loadtest-quic-run.sh.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
WORKFLOW="$(cd "$SCRIPT_DIR/../.." && pwd)/.github/workflows/load-test.yml"

echo "loadtest-quic-run:"

if grep -qE 'scripts/loadtest-quic-run\.sh' "$WORKFLOW"; then
  printf '  ok   load-test.yml runs the QUIC harness through the runner\n'
  exit 0
fi
printf '  FAIL load-test.yml runs the QUIC harness through the runner\n' >&2
exit 1
