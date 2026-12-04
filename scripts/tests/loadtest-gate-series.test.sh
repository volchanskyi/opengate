#!/usr/bin/env bash
# Holds every registration limit in the profiles under the harness's last histogram boundary.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
# shellcheck source=scripts/lib/loadtest-profile.sh
. "$REPO_ROOT/scripts/lib/loadtest-profile.sh"

PASS=0
FAIL=0
FAILURES=()
pass() {
  PASS=$((PASS + 1))
  printf '  ok   %s\n' "$1"
}
fail() {
  FAIL=$((FAIL + 1))
  FAILURES+=("$1")
  printf '  FAIL %s\n' "$1" >&2
}

echo "loadtest gate-series:"

# The harness reports a registration tail past the last finite histogram bucket as that boundary.
# A limit at or above it reads a number that cannot rise, so it can never fail.
BUCKETS_FILE="$REPO_ROOT/server/internal/metrics/registration_pool.go"
if [ ! -f "$BUCKETS_FILE" ]; then
  fail "the registration histogram's buckets are not where the limits are checked against them"
else
  # The declaration may run over several lines, ending at its closing brace.
  buckets_decl="$(sed -n '/^var registrationDurationBuckets/,/}/p' "$BUCKETS_FILE")"
  bounds="$(tr -d '{} \t\n' <<<"${buckets_decl#*\{}")"
  bounds="${bounds%,}"
  top_bucket_ms="$(awk -F, '{ printf "%d", $NF * 1000 }' <<<"$bounds")"
  if [ -z "$top_bucket_ms" ] || [ "$top_bucket_ms" -le 0 ]; then
    fail "could not read the registration histogram's last boundary out of $BUCKETS_FILE"
  else
    pass "the registration histogram's last boundary is ${top_bucket_ms}ms"
    swept=0
    over=""
    while IFS= read -r profile; do
      [ -n "$profile" ] || continue
      while IFS='|' read -r series metric max; do
        [ -n "$series" ] || continue
        case "$series" in */register) ;; *) continue ;; esac
        case "$metric" in latency_*) ;; *) continue ;; esac
        [ "$max" != "null" ] || continue
        swept=$((swept + 1))
        if awk -v m="$max" -v top="$top_bucket_ms" 'BEGIN { exit !(m >= top) }'; then
          over="$over $(basename "$profile") $series $metric=$max"
        fi
      done < <(profile_gates "$profile" | jq -r '.[] | "\(.series)|\(.metric)|\(.max)"')
    done < <(find "$REPO_ROOT/load/profiles" -name '*.yaml' | sort)

    if [ -z "$over" ]; then
      pass "every registration limit sits under it"
    else
      fail "registration limits at or above the last boundary, where the reading cannot rise to meet them:$over"
    fi
    if [ "$swept" -ge 3 ]; then
      pass "swept $swept registration limit(s)"
    else
      fail "swept only $swept registration limit(s) — did the profiles stop naming them?"
    fi
  fi
fi

echo
echo "Summary: $PASS passed, $FAIL failed"
if [ "$FAIL" -gt 0 ]; then
  printf '  - %s\n' "${FAILURES[@]}" >&2
  exit 1
fi
exit 0
