# Nightly Review — Every Session Reads the Runs First

**Enforced by:** [`.claude/hooks/session-start-nightly.sh`](../hooks/session-start-nightly.sh)
(the list), the hold in [`pretooluse-write-guard.sh`](../hooks/pretooluse-write-guard.sh),
[`pretooluse-bash-source-write-guard.sh`](../hooks/pretooluse-bash-source-write-guard.sh) and
[`pretooluse-git-commit-guard.sh`](../hooks/pretooluse-git-commit-guard.sh), over
[`scripts/nightly-review.sh`](../../scripts/nightly-review.sh). **No bypass.** Why:
[below](#why).

The procedure is the [`nightly-review`](../skills/nightly-review/SKILL.md) skill.

## The rules

### The review comes before any change

- Every session starts with a review of the timed workflows' runs not yet reviewed, of the timed
  workflows whose run never came, and of what the newest CI, image build and CD runs found.
- Until each has a written outcome, no file in the project changes and nothing is committed.
  Reading, searching and talking with Ivan stay open, and so do files outside the project: memory
  and the review's own write-up.

### A reported regression is a regression until shown otherwise

- The review looks for evidence that it is real, not for reasons that it is not.
- A failure a plan step already covers is shown to be that same failure: the same step, the same
  error text.

### Every item gets one of four outcomes

| Outcome | Its evidence |
|---|---|
| `regression` | what broke, and the plan step or fast-lane commit that fixes it |
| `broken-test` | why the test, not the product, is wrong |
| `did-its-job` | that its work actually ran: readings pushed, reports uploaded, alerts sent |
| `not-found` | everything checked, and why the reported regression did not show; it goes to Ivan in a modal |

## What is due

- [`nightly-review.sh fetch`](../../scripts/nightly-review.sh) writes
  `.claude/.markers/nightly.due` from GitHub: each finished timed run newer than the newest
  reviewed run of its workflow, and each timed workflow with no run started within its period plus
  12 hours.
- It reads the newest finished run of [`ci.yml`](../../.github/workflows/ci.yml) on a push to
  `dev`, of [`build-image.yml`](../../.github/workflows/build-image.yml) and of
  [`cd.yml`](../../.github/workflows/cd.yml), once each until a write-up records it. Each finding
  there is an item of its own: a job that failed, timed out, could not start or was cancelled, a
  failed step in a job that passed, and a warning or failure annotation. A notice is none.
- A finding's item starts `<run id>.<job id>.<n>`, and its outcome line starts with that word.
- The first review of a timed workflow starts at its newest finished run. A run still going waits
  for the next session; a run started by hand is reviewed by whoever started it.
- A fetch writes `unreachable` before it asks GitHub and keeps it when GitHub cannot be reached, so
  a fetch cut short holds the files, as a missing list and an unanswered one do.
- `nightly-review.sh done <write-up>` refuses a write-up missing an item or giving one no known
  outcome, and on success records each item's run and empties the list.

## Why

- The review is the Chromium project's on-duty engineer, whose first job is that the build works
  and who triages every open failure, applied to the timed runs and to what a push started.
- A timed run starts up to 10 h 35 min after its cron, so a workflow counts as missing only once
  its period plus 12 hours has passed with no run.
- A push to `dev` runs CI, then the image build and CD, none of them timed, so the fetch reads the
  newest run of each beside the timed runs.
- The fetch reads their run lists at the same time and filters them by status itself, since the
  list's own completed filter lags behind a run's finish. With two such runs to read it takes
  4.7 to 5.2 s, and the GraphQL query's steps cost the most, 4.3 to 5.9 s for three runs against
  0.8 s without them.
- A session-start hook past its time limit is cancelled and leaves the old list in place, so the
  hook has 30 s and the fetch marks the list `unreachable` before it asks GitHub.
