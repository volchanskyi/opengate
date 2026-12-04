# Documentation Reflects Live State Only

**Applies to:** all documentation (`docs/**`), and the rule and skill files under
`.claude/`. Comments in code, config and
workflows follow [`code-comments.md`](code-comments.md), which holds them to the
same live state and checks them. Companion to
[`editing-and-scope.md`](editing-and-scope.md) and the
[`docs/README.md`](../../docs/README.md) conventions.

**Enforced by:**
[`scripts/tests/docs-live-state.test.sh`](../../scripts/tests/docs-live-state.test.sh)
(gauntlet shell-tests step). **No bypass.**

Documentation and comments describe only what is currently in place and live.

## The rules

- When something is removed, renamed, or replaced, every doc and comment that
  named it is updated to describe the current system. No note about the old
  state is left, and none is added.
- Behaviour is described positively: what the system does now, not what it
  stopped doing. "The `-data-dir` flag stores …", not "the `-data-dir` flag no
  longer stores the database".

Banned in live docs and comments (non-exhaustive):

- "X was retired / removed / decommissioned / deprecated"
- "the old X", "the previous X", "formerly X", "legacy X" (when X is gone)
- "X is now dormant", "dormant recovery path", "kept for rollback"
- "no longer does X", "used to do X", "previously …", "migrated from X"

## The gate

- The gate's phrase list is narrower than the rule above; clearing the gate is the
  floor. How it matches and what it reads:
  [ADR-080](../../docs/adr/ADR-080-documentation.md).

## Exceptions

- Every ADR is out of the gate's scope: a Context section states the problem the
  decision solved. An ADR's descriptive body still follows this rule
  ([`plans-and-adrs.md`](plans-and-adrs.md#adrs)).
- This rule and [`code-comments.md`](code-comments.md) quote the refused phrases as
  their subject, so the gate skips the two of them.
- Code comments carry concise design rationale under
  [`code-comments.md`](code-comments.md), never narration of removed features.
