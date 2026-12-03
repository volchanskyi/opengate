#!/usr/bin/env bash
# Holds every tracked web test to the test-value analyser, read over the repository as it stands.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
CHECK="$ROOT/scripts/test-value-check.sh"

echo "test-value:"

if [[ ! -x "$CHECK" ]]; then
  printf '  FAIL missing or non-executable: %s\n' "${CHECK#"$ROOT/"}" >&2
  exit 1
fi

sweep_exit=0
sweep_stderr="$("$CHECK" sweep 2>&1 >/dev/null)" || sweep_exit=$?
if [[ "$sweep_exit" = 0 ]]; then
  printf '  ok   every tracked web test clears the analyser\n'
  exit 0
fi
printf '  FAIL repo sweep found violations:\n%s\n' "$sweep_stderr" >&2
exit 1
