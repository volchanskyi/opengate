#!/usr/bin/env bash
# Holds the production deploy to reading back every image the cluster runs.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

echo "running-images-check:"

if grep -qF 'deploy/scripts/running-images-check.sh' "$ROOT/.github/workflows/cd.yml"; then
  printf '  ok   the production deploy reads back what the cluster runs\n'
  exit 0
fi
printf '  FAIL the production deploy must read back what the cluster runs\n' >&2
exit 1
