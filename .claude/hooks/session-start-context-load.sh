#!/usr/bin/env bash
# Emits SessionStart context: mandatory rules, phase status, critical tech debt and recent blocks.
# It always exits 0, since a SessionStart hook never blocks.
set -euo pipefail
# shellcheck source=lib/common.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib/common.sh"

cat >/dev/null 2>&1 || true

repo="$(git rev-parse --show-toplevel 2>/dev/null || echo "$PWD")"
phases="$repo/.claude/phases.md"
techdebt="$repo/.claude/techdebt.md"
session_id="${CLAUDE_SESSION_ID:-unknown}"
uid="${UID:-$(id -u 2>/dev/null || echo 0)}"
blocks_log="${TMPDIR:-/tmp}/claude-${uid}/${session_id}/blocks.log"

read -r -d '' tldr <<'EOF' || true
MANDATORY RULES (enforced by .claude/hooks/, NO bypass):
  - Work on dev only; never commit/push to main (git-commit-guard, git-push-guard)
  - Author = Ivan Volchanskyi <ivan.volchanskyi@gmail.com>; no Co-Authored-By (git-commit-guard)
  - TDD: write failing test BEFORE source code (tdd-gate, bash-source-write-guard, git-commit-guard backup)
  - Order: /refactor -> ./scripts/precommit-gauntlet.sh in the background (a full pass writes gauntlet.pass, good 1 h) -> commit; any edit after /refactor starts it over (refactor-gate.sh, git-commit-guard, git's own pre-commit)
  - The post-commit hook pushes only content both records name and writes the marker the push guard reads; never write .claude/.markers/ by hand (write-guard, bash-source-write-guard)
  - Nightly review first: no file change or commit until every timed run and every CI, image build and CD finding has a written outcome (/nightly-review; write-guard, bash-source-write-guard, git-commit-guard)
  - Every question to Ivan: a web search and a history search since his last message, then a second model reads the modal (question-research-guard, .claude/rules/decision-questions.md)
  - A plan is set active only with nothing open in it, and every commit message ends with a Plan: line (plan-ready-guard, git-commit-guard)
  - Plans live in /home/ivan/opengate/.claude/plans/, NOT ~/.claude/plans/ (write-guard)
  - ADRs in docs/adr/ describe live state — edit in place, never link a plan (write-guard)
  - No NOSONAR / //nolint / sonar.issue.ignore / eslint-disable (write-guard)
  - Use `make e2e`, not bare `npx playwright test` (.claude/rules/tooling.md)

Rules: see /home/ivan/opengate/.claude/rules/ (index in CLAUDE.md).
EOF

phases_section=""
if [ -f "$phases" ]; then
  in_progress=$(awk '/^## In Progress/{flag=1; next} /^## /{flag=0} flag' "$phases" 2>/dev/null | head -20 || true)
  planned=$(awk '/^## Planned/{flag=1; next} /^## /{flag=0} flag' "$phases" 2>/dev/null | head -30 || true)
  last_completed=$(grep -E '^\| (Phase |Structural |Claude |CD Phase |Broad |Test |File |Display |X11 |System |CI |Linux |Agent |SonarCloud |Dev |Device |Coverage |Phase )' "$phases" 2>/dev/null | tail -10 || true)

  phases_section="$(printf '\n--- phases.md ---\n## In Progress\n%s\n\n## Planned\n%s\n\n## Most recent 10 Completed rows:\n%s\n' "$in_progress" "$planned" "$last_completed")"
fi

techdebt_section=""
if [ -f "$techdebt" ]; then
  crithigh=$(awk '/^## (Critical|High)/,/^## /' "$techdebt" 2>/dev/null | head -60 || true)
  techdebt_section="$(printf '\n--- techdebt.md (Critical + High) ---\n%s\n' "$crithigh")"
fi

prior_blocks_section=""
if [ -d "${TMPDIR:-/tmp}/claude-${uid}" ] && [ ! -f "$blocks_log" ]; then
  last_blocks="$(find "${TMPDIR:-/tmp}/claude-${uid}" -maxdepth 2 -name blocks.log -mtime -7 -print0 2>/dev/null \
    | xargs -0 -r cat 2>/dev/null | tail -20 || true)"
  if [ -n "$last_blocks" ]; then
    prior_blocks_section="$(printf '\n--- Recent prior-session blocks (informational) ---\n%s\n' "$last_blocks")"
  fi
fi

full="${tldr}${phases_section}${techdebt_section}${prior_blocks_section}"

MSG="$full" python3 -c '
import json, os, sys
print(json.dumps({
    "hookSpecificOutput": {
        "hookEventName": "SessionStart",
        "additionalContext": os.environ["MSG"],
    }
}))
'
