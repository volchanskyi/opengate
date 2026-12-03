#!/usr/bin/env bash
# Holds the production deploy to asking the helper the running server names where the runner is.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CD="$(cd "$SCRIPT_DIR/../.." && pwd)/.github/workflows/cd.yml"

echo "helper-probe:"

step="$(awk '
  $0 == "      - name: Ask the production helper where this runner comes from" { on = 1; next }
  on && /^      - / { exit }
  on { print }
' "$CD")"
if grep -qF 'deploy/scripts/helper-probe.py' <<<"$step" \
  && grep -qF 'name=="OPENGATE_ICE_SERVERS"' <<<"$step" \
  && grep -qF '/cdn-cgi/trace' <<<"$step"; then
  printf '  ok   the production deploy probes the helper the running server names against the runner'"'"'s address\n'
  exit 0
fi
printf '  FAIL cd.yml has no production step probing the running server'"'"'s helper against the runner'"'"'s address\n' >&2
exit 1
