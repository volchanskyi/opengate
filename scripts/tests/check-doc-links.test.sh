#!/usr/bin/env bash
# Holds the gauntlet to running the doc-link checker with no baseline of known breaks.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
GAUNTLET="$(cd "$SCRIPT_DIR/../.." && pwd)/scripts/precommit-gauntlet.sh"

echo "check-doc-links:"

gauntlet_text="$(cat "$GAUNTLET")"
if grep -qF 'run_check "doc links"' <<<"$gauntlet_text" \
  && ! grep -qF -- '--baseline' <<<"$gauntlet_text"; then
  printf '  ok   gauntlet registers doc-link checker without a baseline\n'
  exit 0
fi
printf '  FAIL gauntlet registers doc-link checker without a baseline\n' >&2
exit 1
