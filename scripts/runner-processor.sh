#!/usr/bin/env bash
# Permits or refuses this runner for a speed job, by the processor model lscpu names: a model
# holding an entry of scripts/lib/refused-processors.sh is refused.
#
# Usage:
#   scripts/runner-processor.sh >>"$GITHUB_OUTPUT"               a performance leg
#   scripts/runner-processor.sh speed-specs >>"$GITHUB_OUTPUT"   the browser speed specs
#
# Exit codes:
#   0  read; prints permitted=true|false and processor=<model>
#   2  lscpu names no processor model, or the argument names no list
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=scripts/lib/refused-processors.sh
. "$HERE/lib/refused-processors.sh"

model="$(lscpu | sed -n 's/^Model name:[[:space:]]*//p' | head -n 1)"
if [ -z "$model" ]; then
  echo "::error::lscpu names no processor model on this runner" >&2
  exit 2
fi

case "${1:-}" in
  "") list=refused_processors ;;
  speed-specs) list=speed_spec_refused_processors ;;
  *)
    echo "::error::$1 names no list of refused processors" >&2
    exit 2
    ;;
esac

permitted=true
while IFS= read -r refused; do
  case "$model" in *"$refused"*) permitted=false ;; esac
done < <("$list")

echo "permitted=$permitted"
echo "processor=$model"
if [ "$permitted" = false ]; then
  echo "::notice::this runner's $model is refused; the next try asks for a fresh runner" >&2
  if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
    printf -- '- Refused a runner with an %s; the next try asks for a fresh runner.\n' "$model" \
      >>"$GITHUB_STEP_SUMMARY"
  fi
fi
