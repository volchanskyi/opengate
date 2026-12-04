#!/usr/bin/env bash
# Enforces .claude/rules/plans-and-adrs.md over docs/adr: a decision record names no
# developer-workflow step.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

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

WORKFLOW='gauntlet|pre-commit|precommit|commit guard|push guard|write guard|refactor gate|refactor marker|nightly review|nightly-review|session start|session-start|[.]claude/hooks/|[.]claude/skills/|claude code|askuserquestion'

# Each paragraph becomes one line prefixed by its start line and the first listed word it holds,
# so a phrase split by a wrap matches.
paragraph_hits() {
  local file="$1"
  awk -v words="$WORKFLOW" '
    function flush() {
      if (buf != "" && match(tolower(buf), words)) {
        printf "%d:%s\n", start, substr(tolower(buf), RSTART, RLENGTH)
      }
      buf = ""
      start = 0
    }
    /^[[:space:]]*$/ { flush(); next }
    {
      if (buf == "") { start = NR; buf = $0 }
      else { buf = buf " " $0 }
    }
    END { flush() }
  ' "$file"
}

echo "adr scope:"

scoped=0
violations=0
while IFS= read -r file; do
  scoped=$((scoped + 1))
  rel="${file#"$REPO_ROOT/"}"
  while IFS= read -r hit; do
    [ -n "$hit" ] || continue
    violations=$((violations + 1))
    fail "$rel:${hit%%:*} names developer workflow: '${hit#*:}'"
  done < <(paragraph_hits "$file")
done < <(find "$REPO_ROOT/docs/adr" -type f -name 'ADR-*.md' | sort)

if [ "$scoped" -eq 0 ]; then
  fail "no decision record was read: docs/adr holds no ADR-*.md"
elif [ "$violations" -eq 0 ]; then
  pass "$scoped decision records name no developer-workflow step"
fi

printf '\nSummary: %d passed, %d failed\n' "$PASS" "$FAIL"
if [ "$FAIL" -gt 0 ]; then
  printf '  - %s\n' "${FAILURES[@]}" >&2
  exit 1
fi
