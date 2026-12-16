# Git Workflow

**Enforced by:** [`.claude/hooks/pretooluse-git-commit-guard.sh`](../hooks/pretooluse-git-commit-guard.sh), [`.claude/hooks/pretooluse-git-push-guard.sh`](../hooks/pretooluse-git-push-guard.sh). **No bypass.**

## Branching

All work happens on `dev`. No exceptions.

- Before starting any work: `git checkout dev && git pull origin dev && git pull origin main`
- Before every push: `git pull --rebase=merges origin dev`, then push. The
  rebase keeps a merge of `main` whole; replayed one commit at a time, `main`'s
  commits collide with `dev`'s own.
- Commit and push to `dev` only
- Never commit or push directly to `main`. `main` receives code exclusively via
  the automated `merge-to-main` CI job after all checks pass on `dev`.

`dev` pulls `main` because a Dependabot **security** update ignores
`target-branch` and opens against the default branch. Every ecosystem in
[`dependabot.yml`](../../.github/dependabot.yml) sets `target-branch: dev`, and
routine version bumps honour it. The lockfile audits read the current advisory
database rather than the diff, so `dev` fails every commit — including a
docs-only one — until the fix is carried across. Pull `main` before the first
commit.

## Commit / push atomicity

- Commit and push are a single handoff: the post-commit hook pushes
  ([`refactor.md`](refactor.md#pushing)); when it cannot, push by hand
  immediately before yielding.
- Never leave committed changes un-pushed after the implementation is complete.

## Commit messages

**Enforced by:** [`pretooluse-git-commit-guard.sh`](../hooks/pretooluse-git-commit-guard.sh),
which hands the message to the `message` mode of
[`scripts/check-comments`](../../scripts/check-comments/). **No bypass.**

- A message describes only the change it carries, in the present tense, under a short
  imperative subject.
- It names no earlier run, failure or old behaviour, no later commit or plan step, no measured
  readings, and never who chose a change.
- It is held to the `link`, `date`, `history` and `person` codes of
  [`code-comments.md`](code-comments.md#what-the-checker-refuses), and to two codes of its own:

  | Code | Refused |
  |---|---|
  | `attribution` | `Ivan`; `my`, `your`, `his`, `her` or `their` before `call`, `choice` or `decision`; `decided`, `chose`, `approved` |
  | `other-commit` | `next`, `later`, `earlier`, `previous` or `follow-on` before `commit`; `was`, `were`, `used to`, `will`, `next step`, `TODO` |

- The last line, the `Plan:` line
  ([`plans-and-adrs.md`](plans-and-adrs.md#every-commit-names-its-plan)), is read by the guard
  alone.

## Identity

Every commit is authored by Ivan Volchanskyi. No co-authors, no co-author
trailers.

- `git config user.name "Ivan Volchanskyi"`
- `git config user.email "ivan.volchanskyi@gmail.com"`
