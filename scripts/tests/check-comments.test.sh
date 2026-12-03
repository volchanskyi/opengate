#!/usr/bin/env bash
# Sweeps every comment in this repository against .claude/rules/code-comments.md.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
TYPESCRIPT="$REPO_ROOT/web/node_modules/typescript"

echo "check-comments:"

status=0
output="$(cd "$REPO_ROOT" && GO111MODULE=off go run ./scripts/check-comments \
  --root "$REPO_ROOT" --typescript "$TYPESCRIPT" sweep 2>&1)" || status=$?
if [[ "$status" -eq 0 ]] && grep -qF " 0 violations" <<<"$output"; then
  printf '  ok   repository sweep finds no violations (%s)\n' "$(tail -1 <<<"$output")"
  exit 0
fi
tail -40 <<<"$output" >&2
printf '  FAIL repository sweep finds no violations (%s)\n' "$(tail -1 <<<"$output")" >&2
exit 1
