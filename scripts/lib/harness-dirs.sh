#!/usr/bin/env bash
# Names the test harness and automation folders, whose code the scanners that ask for tests skip.
# scripts/harness-test-check.py judges the unit tests in the Go folders; the rest hold none.
# shellcheck disable=SC2034
HARNESS_GO_DIRS=(
  server/tests/loadtest
  server/tests/netfault
  server/tests/storeprobe
  server/tests/cpubench
  server/internal/faulttest
  server/internal/testvm
  server/internal/testreaper
  server/internal/testpg
  server/internal/testutil
)
# shellcheck disable=SC2034
HARNESS_OTHER_DIRS=(
  load/k6
  web/e2e
  agent/crates/mesh-agent/tests/harness
  scripts/fault
  deploy/fault
  deploy/perf
)

# in_harness_dir succeeds for a repository-relative path inside any harness folder.
in_harness_dir() {
  local dir
  for dir in "${HARNESS_GO_DIRS[@]}" "${HARNESS_OTHER_DIRS[@]}"; do
    case "$1" in "$dir"/*) return 0 ;; esac
  done
  return 1
}

# harness_go_test succeeds for a Go test file directly inside a Go harness folder.
harness_go_test() {
  local dir
  case "$1" in *_test.go) ;; *) return 1 ;; esac
  for dir in "${HARNESS_GO_DIRS[@]}"; do
    [ "$(dirname "$1")" = "$dir" ] && return 0
  done
  return 1
}
