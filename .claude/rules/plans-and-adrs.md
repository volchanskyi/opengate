# Plans and ADRs

**Enforced by:** [`.claude/hooks/pretooluse-write-guard.sh`](../hooks/pretooluse-write-guard.sh),
[`pretooluse-plan-ready-guard.sh`](../hooks/pretooluse-plan-ready-guard.sh) and
[`pretooluse-git-commit-guard.sh`](../hooks/pretooluse-git-commit-guard.sh). **No bypass.**

## Plans

- All agent plans live in **this repo's** `.claude/plans/` directory
  (`/home/ivan/opengate/.claude/plans/`), never the global `~/.claude/plans/`.
- Use a descriptive kebab-case name (`fix-auth-bug.md`,
  `phase-16-feature.md`). Never an auto-generated random name.
- If plan mode suggests a path under `~/.claude/plans/`, use the project-local
  path instead.

### A plan states its status, and starts with nothing open

**Enforced by:**
[`pretooluse-plan-ready-guard.sh`](../hooks/pretooluse-plan-ready-guard.sh) and a second model, a
`prompt` hook on `Write` in [`settings.json`](../settings.json). **No bypass.** Why:
[below](#why).

- The first line under a plan's title is its status, then the reason after a full stop:
  `Status: draft`, `active`, `parked` or `blocked`.
- A plan is set active only with nothing open in it: no question, no open-question heading, no
  "not yet answered", "to be decided", "undecided" or "TBD", no choice left unmade, and every step
  saying what it changes and how it is known done. Each open point is settled with Ivan in a modal
  ([`decision-questions.md`](decision-questions.md)) first.
- An active plan is rewritten whole with `Write`, so the second model reads all of it.

### A fix found along the way rides the active plan

- While a plan is active, a fix found along the way goes into that plan's next commit, after Ivan's
  yes in a modal stating its risk, its effect on speed and its upkeep.
- With no active plan, a fix gets its own commit.
- The fast lane: a fix for production being down, or for deploys failing, gets its own commit at
  once, whatever plan is active.

### Every commit names its plan

**Enforced by:**
[`pretooluse-git-commit-guard.sh`](../hooks/pretooluse-git-commit-guard.sh). **No bypass.**

The commit message's last line is one of:

| Line | Accepted when |
|---|---|
| `Plan: .claude/plans/<name>.md` | the plan is on disk and active, or this commit removes it while adding its `phases.md` row |
| `Plan: none` | no plan is active |
| `Plan: fast lane` | the newest [`cd.yml`](../../.github/workflows/cd.yml) run failed, or production's health address — the one its edge smoke test reaches — answers anything but 200 |

### Delete a plan the moment its work is done (MANDATORY)

**Enforced by:** [`scripts/tests/plans-retirement.test.sh`](../../scripts/tests/plans-retirement.test.sh) (gauntlet shell-tests step). **No bypass.**

- The commit that lands a plan's final implementation MUST also `git rm` the
  plan and add its [`phases.md`](../phases.md) row in the same commit.
- `phases.md` rows link no plan. The consistency gate refuses one that does.

### Plans vs memory

- **Plans** (`.claude/plans/`) — implementation details, steps, task
  breakdowns. Always a `.md` file in this directory.
- **Memory** (`~/.claude/projects/.../memory/`) — cross-session recall only:
  user preferences, project context, references. Never plans or task details.

## The state files: index, ledger, register

**Enforced by:**
[`scripts/tests/state-index-density.test.sh`](../../scripts/tests/state-index-density.test.sh)
(gauntlet shell-tests step). **No bypass.**

The ADR is the only home of a decision and its why. The three state files are
pointers with just enough text to let a reader choose a link:

| File | Role | Cap |
|---|---|---|
| [`decisions.md`](../decisions.md) | **Index** — number → one line → phase → status → link | 200 characters of prose per row |
| [`phases.md`](../phases.md) | **Ledger** — what shipped, in what order, linking the ADRs | 300 characters of prose per row |
| [`techdebt.md`](../techdebt.md) | **Register** — what is still owed, by severity, and its pay-down trigger | no cap; an entry states the debt, not a decision |

- Links, ADR numbers, phase names, dates and table scaffolding do not count
  against a cap. Only prose does.
- The gate checks the index is complete in both directions: every
  `docs/adr/ADR-*.md` has exactly one `decisions.md` row, and every row resolves
  to a file.
- **Shorten by moving, never by deleting.** Anything substantive the ADR does
  not carry is written into the ADR first.
- A row that cannot say what shipped inside its cap is describing a decision,
  and belongs in an ADR.
- After significant work, `phases.md` and `techdebt.md` are brought up to date.

### Adding a techdebt entry

**MANDATORY, every session.** A new entry in [`techdebt.md`](../techdebt.md) is
never written without the user's say-so.

- Resolve a debt found during the work, in the same change. Registering it is
  not a substitute for fixing it.
- Where it cannot be resolved, ask the user first. The question carries a
  summary in plain language — what is wrong, what it costs, and what would fix
  it — with no jargon, no terms of art, and no file or tool names standing in
  for an explanation.
- Write the entry only after the user agrees.
- Editing or removing an existing entry is not covered by this rule.

## ADRs

- Every ADR describes **live state**. ADRs are edited in place to stay accurate;
  `git log --follow` per file is the audit trail.
- There is no superseded status and no supersession chain. When a decision
  changes, its ADR is rewritten to say what is true now.
- When a decision leaves nothing behind, its ADR is deleted and anything still
  live merges into the ADR that replaced it.
- Numbers are never reused. Gaps are expected.
- A minor fix or patch does not get an ADR. It belongs in the ADR whose decision
  it refines, or nowhere.
- An ADR records a decision about the product, the infrastructure it runs on, or
  CI/CD. Developer workflow — the session review, hooks, the gauntlet, the
  commit's records, plans, decision questions, and the rules and skills behind
  them — is never written into an existing ADR or a new one. Its why lives in its
  rule file. [`adr-scope.test.sh`](../../scripts/tests/adr-scope.test.sh) (the
  shell tests, in the gauntlet and CI) fails an ADR naming one of those steps.

When recording a new decision:

1. Add a file in [`docs/adr/`](../../docs/adr/) with the next number, carrying
   `number:` and `title:` frontmatter.
2. Add an index row in [`.claude/decisions.md`](../decisions.md).

### No plan links from docs

- No ADR and no page under `docs/` links a plan. Fold what matters inline.
- Enforced by [`pretooluse-write-guard.sh`](../hooks/pretooluse-write-guard.sh)
  and by [`scripts/check-doc-links`](../../scripts/check-doc-links/), which
  scans `docs/**` and `.claude/**` minus `.claude/plans/**`.

## Why

- Each commit costs a full gauntlet run and a CI run, so a fix found along the way rides the active
  plan's next commit, and a plan starts only once no question to Ivan is left in it.
- A plan set active with nothing open is the Definition of Ready Microsoft, GitLab and Scrum teams
  agree before work starts, and stricter than Rust's RFCs, which list the points left to settle
  during the work.
- A fix riding the active plan's next commit is the release train Firefox runs, and the grouping
  Dependabot gives this project's updates; the fast lane is Firefox's uplift.
- A second model reads the whole plan for a choice left unmade or a step that does not say what to
  do, so an active plan is rewritten whole. Its answers vary from run to run, so it carries no test.
