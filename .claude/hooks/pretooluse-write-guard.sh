#!/usr/bin/env bash
# Refuses user-global plans, plan links in decisions, suppressions, writes into .claude/.markers/,
# tests of a hook, skill or script, and harness unit tests of glue.
set -euo pipefail
# shellcheck source=lib/common.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib/common.sh"
enable_fail_closed_hook

parse_input_fields tool_name tool_input.file_path tool_input.content tool_input.old_string \
  tool_input.new_string tool_input.replace_all tool_input.edits

tool="${HOOK_TOOL_NAME:-}"
case "$tool" in
  Write | Edit | MultiEdit) : ;;
  *) exit 0 ;;
esac

path="${HOOK_TOOL_INPUT_FILE_PATH:-}"
[ -n "$path" ] || exit 0

case "$path" in
  /home/ivan/.claude/plans/* | "$HOME/.claude/plans/"* | ~/.claude/plans/*)
    block plans-wrong-dir "Write/Edit refused: $path is under the user-global ~/.claude/plans/. Plans must live in /home/ivan/opengate/.claude/plans/. .claude/rules/plans-and-adrs.md."
    ;;
esac

new_content=""
case "$tool" in
  Write) new_content="${HOOK_TOOL_INPUT_CONTENT:-}" ;;
  Edit) new_content="${HOOK_TOOL_INPUT_NEW_STRING:-}" ;;
  MultiEdit) new_content="${HOOK_TOOL_INPUT_EDITS:-}" ;;
esac

# A plan is deleted when its work lands, so a decision record linking one rots.
if grep -qE '(^|/)docs/adr/ADR-[0-9]+.*\.md$' <<<"$path"; then
  if grep -qE '\]\([^)]*plans/[^)]*\.md' <<<"$new_content"; then
    block adr-plan-link "Write/Edit refused: $path links a plan file ( ](…plans/….md) ). A plan is deleted when its work lands, so an ADR linking one rots. Fold the rationale inline. .claude/rules/plans-and-adrs.md."
  fi
fi

if [ -n "$new_content" ]; then
  while IFS= read -r -d '' pattern_pair; do
    pattern="${pattern_pair%%|*}"
    label="${pattern_pair#*|}"
    if grep -qE "$pattern" <<<"$new_content"; then
      block sonar-suppress "Write/Edit refused: introduces ${label} in $path. .claude/rules/sonarcloud.md: no suppression without approval. Restructure the code so the linter is satisfied."
    fi
  done < <(printf '%s\0%s\0%s\0%s\0%s\0' \
    'NOSONAR|NOSONAR comment' \
    '//[[:space:]]*nolint|//nolint directive' \
    '#[[:space:]]*nolint:|#nolint: directive' \
    'sonar\.issue\.ignore\.multicriteria|sonar.issue.ignore.multicriteria entry' \
    'eslint-disable|eslint-disable directive')
fi

# Each marker is written by the step it proves, so a hand-written one proves nothing.
case "$path" in
  .claude/.markers/* | */.claude/.markers/*)
    block markers-direct-write "Write/Edit refused: $path is a marker. It is written by the step it proves — scripts/refactor-gate.sh start/finish, the post-commit hook — never by hand. .claude/rules/refactor.md."
    ;;
esac

# The load-test kit is proven by the nightly legs that run it, so it holds no unit test. A script is
# fixed to do what it was built for; a test pinning its behaviour keeps a fault green.
if rel="$(project_relative_path "$path")"; then
  case "$rel" in
    server/tests/loadtest/*_test.go | server/tests/storeprobe/*_test.go | server/tests/cpubench/*_test.go)
      block loadtest-test "Write/Edit refused: $rel is a unit test of the load-test kit, which holds none; the nightly legs that run it prove it. .claude/rules/test-value.md."
      ;;
  esac
  export HOOK_TOOL_INPUT_CONTENT HOOK_TOOL_INPUT_OLD_STRING HOOK_TOOL_INPUT_NEW_STRING
  export HOOK_TOOL_INPUT_REPLACE_ALL HOOK_TOOL_INPUT_EDITS
  reason="$(python3 "$(dirname "${BASH_SOURCE[0]}")/lib/script-test.py" "$tool" "$path" "$rel")"
  if [ -n "$reason" ]; then
    block script-test "Write/Edit refused: $reason A script that misbehaves is fixed, never pinned by a test. A check that reads the real repository stays. .claude/rules/test-value.md."
  fi
fi

# A harness unit test calls harness code of six or more paths; a test of glue is refused.
# shellcheck source=../../scripts/lib/harness-dirs.sh
source "$PROJECT_ROOT/scripts/lib/harness-dirs.sh"
if rel="$(project_relative_path "$path")" && harness_go_test "$rel"; then
  after="$(mktemp --suffix=_test.go)"
  status=0
  if python3 "$(dirname "${BASH_SOURCE[0]}")/lib/resulting.py" "$tool" "$path" >"$after"; then
    reason="$(cd "$PROJECT_ROOT" && python3 scripts/harness-test-check.py file \
      "$(dirname "$rel")" "$rel" "$after" 2>&1)" || status=$?
  fi
  rm -f "$after"
  if [ "$status" -ne 0 ]; then
    block harness-test "Write/Edit refused: ${reason//$'\n'/; } A harness unit test calls harness code with six or more paths through it; glue goes untested. .claude/rules/test-value.md."
  fi
fi

# Memory and the review's own write-up live outside the project, so the hold leaves them open.
if project_relative_path "$path" >/dev/null && ! nightly_review_done; then
  block nightly-review "Write/Edit refused: $path is in the project, and the nightly review is not done. $(nightly_hold_reason) .claude/rules/nightly-review.md."
fi

exit 0
