# OpenGate — Project Rules Index

This file is a one-page index. Each rule lives in its own focused file under
[`.claude/rules/`](.claude/rules/). MANDATORY rules are enforced
deterministically by [`.claude/hooks/`](.claude/hooks/) — **no bypass mechanism
exists**. Editing [`.claude/settings.json`](.claude/settings.json) is the only
way to change hook behavior; no flag, comment, or environment variable bypasses
any hook.

## Project State — Read Before Starting Work

**MANDATORY.** Read these three files at session start:

- [`.claude/phases.md`](.claude/phases.md) — **ledger**: what the system is made
  of, in the order it arrived, linking the ADRs
- [`.claude/techdebt.md`](.claude/techdebt.md) — **register**: what is still
  owed, by severity
- [`.claude/decisions.md`](.claude/decisions.md) — **index**: number → one line →
  link (full ADRs in [`docs/adr/`](docs/adr/))

What they hold, their caps, what changes after significant work, and the ADRs:
[`plans-and-adrs.md`](.claude/rules/plans-and-adrs.md). **Never add a techdebt
entry without asking first**
([`plans-and-adrs.md`](.claude/rules/plans-and-adrs.md#adding-a-techdebt-entry)).

Developer docs start at [`docs/Home.md`](docs/Home.md); how they are kept:
[`editing-and-scope.md`](.claude/rules/editing-and-scope.md#docs-is-the-canonical-developer-documentation).

## Workflow Rules

| Rule | Concern | Enforced by |
|---|---|---|
| [`rules/git.md`](.claude/rules/git.md) | branching (`dev` only), identity, commits and their messages, push | `pretooluse-git-commit-guard.sh` (with `check-comments message`), `pretooluse-git-push-guard.sh` |
| [`rules/tdd.md`](.claude/rules/tdd.md) | write failing test before product or infrastructure code | `pretooluse-tdd-gate.sh`, `pretooluse-bash-source-write-guard.sh` |
| [`rules/tests-determinism.md`](.claude/rules/tests-determinism.md) | tests always run — no silent skips (Go/web/Rust) | `pretooluse-test-skip-guard.sh` |
| [`rules/test-value.md`](.claude/rules/test-value.md) | a test asserts on the code that ships and restores what it patches; no test for a hook, skill or script; a harness unit test covers code of six or more paths, and the load-test kit holds none | `pretooluse-test-value-guard.sh`, `test-value.test.sh`, `pretooluse-write-guard.sh`, `harness-test-check.py` |
| [`rules/assertion-determinism.md`](.claude/rules/assertion-determinism.md) | an assertion is not a pipeline — a match lost to `SIGPIPE` reads as a pass | `pipefail-sigpipe.test.sh` |
| [`rules/refactor.md`](.claude/rules/refactor.md) | `/refactor`, then the gauntlet, whose full pass writes the record the commit needs, then the commit | `refactor-gate.sh`; `precommit-gauntlet.sh` writes the pass; commit guard and `git-pre-commit.sh` check both records; push guard reads the marker |
| [`rules/nightly-review.md`](.claude/rules/nightly-review.md) | every session reads the timed runs and what CI, the image build and CD found first; no file change or commit until each has a written outcome | `session-start-nightly.sh`, the write guards, the commit guard |
| [`rules/decision-questions.md`](.claude/rules/decision-questions.md) | a question to Ivan shows its research: two searches first, a problem and its blocker, short sentences, and each option's blocks | `pretooluse-question-research-guard.sh`, a second model on every modal |
| [`rules/sonarcloud.md`](.claude/rules/sonarcloud.md) | quality-gate workflow; no suppressions without approval | `pretooluse-write-guard.sh` |
| [`rules/coverage-exclusions.md`](.claude/rules/coverage-exclusions.md) | exclusions/suppressions are a last resort; per-entry justification, no directory globs | `sonar-coverage-exclusion-guard.sh` |
| [`rules/plans-and-adrs.md`](.claude/rules/plans-and-adrs.md) | plans location, a plan set active only with nothing open, fixes riding the active plan, the commit's `Plan:` line, deleting a plan when its work lands, the state files, ADRs as live state and free of developer workflow | `pretooluse-write-guard.sh`, `pretooluse-plan-ready-guard.sh`, a second model on plan writes, the commit guard, `adr-scope.test.sh` |
| [`rules/tool-versions.md`](.claude/rules/tool-versions.md) | one version, written down once — local and CI provision from the same manifest, and a typed install names the pin | `tool-version-parity.test.sh`, `toolchain-parity.sh`, `pretooluse-tool-install-guard.sh` |
| [`rules/cache-hygiene.md`](.claude/rules/cache-hygiene.md) | reclaim local build caches at every session start and after every push | `post-push-clean-caches.sh`, `posttooluse-cache-clean.sh` |
| [`rules/ci-cd-determinism.md`](.claude/rules/ci-cd-determinism.md) | a CI/CD step whose work was refused must not report success: caches read back, errexit off for a status, a job's status stated, only alerts outlive a cancel | `ci-cd-determinism.test.sh`, `rule-check-binding.test.sh`, `assert-cache-written.sh` |
| [`rules/workflow-inputs.md`](.claude/rules/workflow-inputs.md) | what a workflow hands a script reaches it named in the calling job, as a value, by a stated method | `workflow-inputs.test.sh`, `rule-check-binding.test.sh` |
| [`rules/docs-live-state.md`](.claude/rules/docs-live-state.md) | docs describe live state only | `docs-live-state.test.sh` |
| [`rules/code-comments.md`](.claude/rules/code-comments.md) | every comment is a short positive statement about the code it sits on | `pretooluse-comment-check.sh`, `check-comments.test.sh` |
| [`rules/resource-conservation.md`](.claude/rules/resource-conservation.md) | a completed operation gives back what it took; a counter is not a measurement | `conservation_test.go`, `hijacked-request-context.yaml` |

## Code and Process Conventions

- [`rules/code.md`](.claude/rules/code.md) — Rust / Go / TypeScript conventions + wire protocol
- [`rules/cross-agent.md`](.claude/rules/cross-agent.md) — shared entry point, skills, hooks, and client-specific configuration
- [`rules/editing-and-scope.md`](.claude/rules/editing-and-scope.md) — numbered-list edit protocol, no silent SKIP, zero-manual-install, audit/refactor scope, `/docs` is canonical and its three-tree seam (`docs-seam.test.sh`)
- [`rules/tooling.md`](.claude/rules/tooling.md) — `make` targets, local toolchains, `make e2e` rule, past lessons
