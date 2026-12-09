#!/usr/bin/env bash
# Runs the browser-side scenarios beside a machine-side harness once its walk starts, technicians
# signed in first; where the ladder gives, k6 stops and goes on with the phases the harness walks.
#
# Environment:
#   LOADTEST_TECHNICIANS_READY  the file the harness waits for before its walk (required)
#   LOADTEST_K6_ALONGSIDE_TIMEOUT_SECONDS  how long to wait for each harness line (default 900)
#   LOADTEST_K6_ALONGSIDE_POLL_SECONDS  gap between looks (default 2)
#   plus everything scripts/loadtest-k6-run.sh reads
#
# Usage:
#   loadtest-k6-alongside.sh <harness-output-path> <scenario>...
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

SIGN_IN_ANNOUNCEMENT='Technicians may sign in'
FILED_ANNOUNCEMENT='Estate filed'
WALK_ANNOUNCEMENT='Walk started at'
LADDER_ANNOUNCEMENT='Ladder gave at'
# How long k6 has to stop on the first interrupt before a second one ends the journeys in flight.
STOP_GRACE_SECONDS=5
TIMEOUT="${LOADTEST_K6_ALONGSIDE_TIMEOUT_SECONDS:-900}"
POLL="${LOADTEST_K6_ALONGSIDE_POLL_SECONDS:-2}"

# The technicians' accounts, signed in for this run and removed with it.
ACCOUNTS=""
# Each scenario's running k6, by scenario.
declare -A RUNNING=()

usage() {
  echo "usage: $0 <harness-output-path> <scenario>..." >&2
}

walk_started_at() {
  local log="$1" announced line
  [ -f "$log" ] || return 1
  announced="$(grep -F "$WALK_ANNOUNCEMENT" "$log" || true)"
  line="${announced##*$'\n'}"
  [[ "$line" =~ ([0-9]+)[[:space:]]*$ ]] || return 1
  printf '%s\n' "${BASH_REMATCH[1]}"
}

# ladder_walk_on prints the phase the walk goes on from and its second, once the ladder gave.
ladder_walk_on() {
  local log="$1" announced
  [ -f "$log" ] || return 1
  announced="$(grep -F "$LADDER_ANNOUNCEMENT" "$log" || true)"
  [[ "$announced" =~ walking\ on\ from\ ([^[:space:]]+)\ at\ ([0-9]+) ]] || return 1
  printf '%s %s\n' "${BASH_REMATCH[1]}" "${BASH_REMATCH[2]}"
}

announced() {
  local log="$1" line="$2"
  [ -f "$log" ] || return 1
  grep -qF "$line" "$log"
}

await_sign_in() {
  local log="$1" deadline=$((SECONDS + TIMEOUT))
  while [ "$SECONDS" -lt "$deadline" ]; do
    announced "$log" "$SIGN_IN_ANNOUNCEMENT" && return 0
    sleep "$POLL"
  done
  echo "::error::the harness did not say the technicians may sign in within ${TIMEOUT}s, so no technician load was offered." >&2
  return 1
}

await_walk() {
  local log="$1" deadline=$((SECONDS + TIMEOUT)) started
  while [ "$SECONDS" -lt "$deadline" ]; do
    if announced "$log" "$FILED_ANNOUNCEMENT" && started="$(walk_started_at "$log")"; then
      printf '%s\n' "$started"
      return 0
    fi
    sleep "$POLL"
  done
  echo "::error::the harness did not file an estate and say when it started walking within ${TIMEOUT}s, so no technician load was offered and the leg varies its own variable against nothing." >&2
  return 1
}

# tell_harness writes the ready file whole, so the harness never reads half a word.
tell_harness() {
  local ready="$1" word="$2"
  printf '%s\n' "$word" >"$ready.writing"
  mv "$ready.writing" "$ready"
}

# sign_in signs every scenario's technicians in at once, each into a file of its own, and tells the
# harness how it went.
sign_in() {
  local ready="$1" accounts="$2"
  shift 2
  local -A signing=()
  local scenario refused=()
  for scenario in "$@"; do
    "$ROOT/scripts/loadtest-k6-run.sh" --sign-in "$scenario" "$accounts/$scenario.json" &
    signing["$scenario"]=$!
  done
  for scenario in "${!signing[@]}"; do
    wait "${signing[$scenario]}" || refused+=("$scenario")
  done
  if [ "${#refused[@]}" -gt 0 ]; then
    tell_harness "$ready" "refused: the technicians of ${refused[*]} did not sign in"
    echo "::error::the technicians of ${refused[*]} did not sign in, so the walk does not start." >&2
    return 1
  fi
  tell_harness "$ready" signed-in
}

main() {
  if [ "$#" -lt 2 ]; then
    usage
    return 2
  fi

  local log="$1"
  shift
  local ready="${LOADTEST_TECHNICIANS_READY:?LOADTEST_TECHNICIANS_READY must name the file the harness waits for}"

  await_sign_in "$log" || return 1
  ACCOUNTS="$(mktemp -d)"
  trap 'rm -rf "$ACCOUNTS"' EXIT
  sign_in "$ready" "$ACCOUNTS" "$@" || return 1

  local started
  started="$(await_walk "$log")" || return 1

  local elapsed=$(($(date +%s) - started))
  [ "$elapsed" -ge 0 ] || elapsed=0
  export LOADTEST_WALK_ELAPSED_SECONDS="$elapsed"
  echo "joining the walk ${elapsed}s in"

  start_scenarios "$@"
  local walk_on=""
  while any_running; do
    walk_on="$(ladder_walk_on "$log")" && break
    sleep "$POLL"
  done
  if [ -z "$walk_on" ]; then
    finish
    return
  fi

  # The technicians leave the overload with the machines and come back for the phases left.
  local from at failed=0
  read -r from at <<<"$walk_on"
  echo "the ladder gave; k6 stops and goes on from $from"
  stop_at_break || failed=1
  rm -f "$ACCOUNTS/stopped-at-break"
  elapsed=$(($(date +%s) - at))
  [ "$elapsed" -ge 0 ] || elapsed=0
  export LOADTEST_WALK_FROM_PHASE="$from" LOADTEST_WALK_ELAPSED_SECONDS="$elapsed"
  start_scenarios "$@"
  finish || failed=1
  return "$failed"
}

# start_scenarios runs every scenario at once, each presenting addresses from a block of its own,
# since the profile describes the whole night.
start_scenarios() {
  local scenario
  RUNNING=()
  for scenario in "$@"; do
    LOADTEST_TECHNICIANS="$ACCOUNTS/$scenario.json" \
      LOADTEST_K6_STOPPED_AT_BREAK="$ACCOUNTS/stopped-at-break" \
      "$ROOT/scripts/loadtest-k6-run.sh" "$scenario" "$ROOT/load/k6/scenarios/$scenario.js" &
    RUNNING["$scenario"]=$!
  done
}

# any_running reports whether a scenario's k6 is still going.
any_running() {
  local pid
  for pid in "${RUNNING[@]}"; do
    kill -0 "$pid" 2>/dev/null && return 0
  done
  return 1
}

# finish waits for every scenario's k6 and fails where one did not finish.
finish() {
  local scenario failed=0
  for scenario in "${!RUNNING[@]}"; do
    if ! wait "${RUNNING[$scenario]}"; then
      echo "::error::k6 scenario $scenario did not finish; this leg is short of its technician numbers." >&2
      failed=1
    fi
  done
  return "$failed"
}

# interrupt_all interrupts the k6 each scenario's run started.
interrupt_all() {
  local pid
  for pid in "${RUNNING[@]}"; do
    pkill -INT -P "$pid" || true
  done
}

# stop_at_break interrupts every k6 at once, and again where one is still going after the grace.
stop_at_break() {
  local deadline=$((SECONDS + STOP_GRACE_SECONDS))
  : >"$ACCOUNTS/stopped-at-break"
  interrupt_all
  while any_running && [ "$SECONDS" -lt "$deadline" ]; do
    sleep 1
  done
  if any_running; then
    interrupt_all
  fi
  finish
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  main "$@"
fi
