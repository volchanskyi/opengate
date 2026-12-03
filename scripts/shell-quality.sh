#!/usr/bin/env bash
# Runs the shell syntax, static-analysis, formatting and test checks.

set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$HERE/.." && pwd)"
POLICY_CHECKER="$HERE/check-shell-policy.sh"

die() {
  printf 'shell-quality: ERROR: %s\n' "$1" >&2
  exit 1
}

# require_tools checks ShellCheck and shfmt against their pins through require-tool.sh.
require_tools() {
  local tool
  for tool in shellcheck shfmt; do
    "$HERE/require-tool.sh" "$tool" || die "$tool is not the pinned version; see above"
  done
}

tracked_scripts() {
  git -C "$ROOT" ls-files -z -- '*.sh'
}

changed_scripts() {
  local base="$1"
  {
    git -C "$ROOT" diff --name-only --diff-filter=ACMR -z "$base" -- '*.sh'
    git -C "$ROOT" ls-files --others --exclude-standard -z -- '*.sh'
  }
}

read_files() {
  local mode="$1"
  local base="${2:-}"
  local relative
  FILES=()

  if [ "$mode" = "changed" ]; then
    while IFS= read -r -d '' relative; do
      [ -f "$ROOT/$relative" ] && FILES+=("$ROOT/$relative")
    done < <(changed_scripts "$base")
  else
    # A script deleted from disk stays listed until the deletion is staged.
    while IFS= read -r -d '' relative; do
      [ -f "$ROOT/$relative" ] && FILES+=("$ROOT/$relative")
    done < <(tracked_scripts)
  fi
}

check_files() {
  [ "${#FILES[@]}" -gt 0 ] || exit 0
  require_tools

  for file in "${FILES[@]}"; do
    bash -n "$file"
  done
  (
    cd "$ROOT"
    shellcheck --severity=style -x "${FILES[@]}"
    shfmt -d "${FILES[@]}"
  )
  "$POLICY_CHECKER"
}

format_files() {
  require_tools
  read_files all
  [ "${#FILES[@]}" -gt 0 ] || exit 0
  (cd "$ROOT" && shfmt -w "${FILES[@]}")
}

# tree_state prints each path git lists as changed or untracked beside its content's hash, so an
# edit to a file already changed before the test still moves it.
tree_state() {
  local entry path i
  local present=() hashes=()
  while IFS= read -r -d '' entry; do
    path="${entry:3}"
    case "$entry" in
      # A rename or copy names its source in the next field, which is skipped.
      R* | C*) IFS= read -r -d '' _ ;;
    esac
    if [ -f "$ROOT/$path" ]; then
      present+=("$path")
    else
      printf 'deleted %s\n' "$path"
    fi
  done < <(git -C "$ROOT" status --porcelain=v1 -z --untracked-files=all)
  [ "${#present[@]}" -gt 0 ] || return 0
  # One hash-object call reads every present file, printing one hash per path in order.
  mapfile -t hashes < <(git -C "$ROOT" hash-object -- "${present[@]}")
  for i in "${!present[@]}"; do
    printf '%s %s\n' "${hashes[$i]}" "${present[$i]}"
  done
}

# run_tests runs every shell test, untracked ones included, and fails one that leaves the repository
# otherwise than it found it.
run_tests() {
  local test_file rel before after path
  local tests=() failed=()

  while IFS= read -r -d '' rel; do
    [ -f "$ROOT/$rel" ] && tests+=("$ROOT/$rel")
  done < <(
    git -C "$ROOT" ls-files -z --cached --others --exclude-standard -- \
      'scripts/tests/*.test.sh' 'deploy/tests/*.test.sh'
  )

  [ "${#tests[@]}" -gt 0 ] || die "no shell tests found"
  for test_file in "${tests[@]}"; do
    rel="${test_file#"$ROOT/"}"
    # A test runs as an executable, so a file missing its executable bit fails here.
    if [ ! -x "$test_file" ]; then
      printf 'shell-quality: not executable: %s — chmod +x it\n' "$rel" >&2
      failed+=("$rel")
      continue
    fi
    printf '▶ %s\n' "$rel"
    before="$(tree_state)"
    if ! "$test_file"; then
      failed+=("$rel")
    fi
    after="$(tree_state)"
    if [ "$before" != "$after" ]; then
      while IFS= read -r path; do
        printf 'shell-quality: %s changed the repository: %s\n' "$rel" "$path" >&2
      done < <(comm -3 <(sort <<<"$before") <(sort <<<"$after") | sed -E 's/^[[:space:]]*[^ ]+ //' | sort -u)
      failed+=("$rel (the repository)")
    fi
  done

  if [ "${#failed[@]}" -gt 0 ]; then
    printf 'shell-quality: %d failed:\n' "${#failed[@]}" >&2
    printf '  %s\n' "${failed[@]}" >&2
    exit 1
  fi
}

case "${1:-}" in
  check)
    read_files all
    check_files
    ;;
  changed)
    [ "$#" -eq 2 ] || die "usage: scripts/shell-quality.sh changed <base>"
    read_files changed "$2"
    check_files
    ;;
  format)
    format_files
    ;;
  test)
    run_tests
    ;;
  *)
    die "usage: scripts/shell-quality.sh {check|changed <base>|format|test}"
    ;;
esac
