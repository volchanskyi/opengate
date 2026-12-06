# Decision Questions — A Question Shows Its Research

**Enforced by:**
[`.claude/hooks/pretooluse-question-research-guard.sh`](../hooks/pretooluse-question-research-guard.sh)
(the two searches) and a second model, a `prompt` hook on `AskUserQuestion` in
[`settings.json`](../settings.json) (what the question carries). **No bypass.** Why:
[below](#why).

Companion to [`plans-and-adrs.md`](plans-and-adrs.md), which holds a plan to nothing open before
it is set active. This governs every question put to Ivan.

## The rules

### Every question goes in the modal

- A question or a decision for Ivan is asked through the `AskUserQuestion` modal, never as a list
  at the end of a reply. The reply around it only reports.
- Up to four questions a call.

### Research comes before the options

- Since Ivan's last message, two searches come first: a web search on how others do it, and a
  search of git and GitHub Actions history for an earlier attempt here.
- The guard reads the session log and refuses a modal missing either one. A tool result, a modal
  answer included, is not a message Ivan typed, so it does not reset the count.
- Research covers every decision: architecture, CI, tests, tooling.
- The research looks for the simplest solution: the least to build and keep, often what a
  well-known product or library does by default. It is one of the options, and its summary opens
  with "Simplest found."

### How a question is laid out

- The question has two labeled parts, in order: `Problem:` what happened, with the number that
  shows it; `Blocker:` what cannot go ahead until Ivan chooses. A reader who sees only the modal
  can answer from them. It asks nothing more; the options are the choice.
- Each option has a label of 2 to 5 words, with no marker.
- Its summary is one or two short sentences saying what it does. The first option's summary
  opens with "Recommended." when there is one, after "Simplest found." when both apply; neither
  counts among its sentences.
- Its side panel, the option's `preview`, holds these headed blocks in this order:

  | Block | Holds |
  |---|---|
  | What it does | the change, in the project's own terms |
  | Good | what it gains |
  | Bad | what it costs or risks |
  | Who does it this way | a named product, project or standard with a source — NinjaOne, Netdata, MeshCentral, Datto, Intune — or a plain statement that the research found none |
  | Speed | the effect on the product's or the tooling's speed, measured where it can be, or said to be unmeasured |
  | Upkeep | lines to keep, tests, what breaks it on an update; never what the research cost |
  | Test | only when the option adds a test or check: why it might be unneeded, then why it stays |
  | What you'd see | a concrete scenario of what a technician or Ivan sees under it |

- A multi-select question has no side panel, so each summary carries the same blocks.

### Sentences are short

- One idea a sentence: about 15 words, never more than 20.
- At most one comma a sentence. A comma inside a number such as 4,000 does not count.
- No brackets and no semicolons.

### Words are plain, and only what is new is explained

- The thing itself, never a term of art standing in for an explanation: "how many separate
  measurements the server keeps per machine", not "cardinality".
- The project's own names for things — customer, site, machine — and never an invented one.
- A new library, tool, concept or design pattern an option brings in is explained once, in one
  short sentence. A threat named says how it would happen in OpenGate.
- What Ivan works with daily is never explained: GitHub, CI, commits, the gauntlet, the nightly
  review, plans, ADRs, hooks, Docker, Kubernetes, Postgres, VictoriaMetrics, quic-go, k6, the
  agent, the server, the web console and the load-test harness.

### A test is argued against before it is proposed

- A test or check named says what it catches: "it checks X, so that Y cannot happen unnoticed".
- A test is proposed only after arguing it is not needed. It stays only when the failure it catches
  would otherwise pass unnoticed.
- A failure that shows itself at once — everything refused, an empty answer, a commit that takes
  its whole time limit — needs no test.

### Answers are checked against earlier answers

- Each answer is read against the answers before it, and a conflict between two is asked about at
  once.

## How the checks read

- The guard finds Ivan's last typed message in the log at the hook input's `transcript_path`, and
  after it a `WebSearch`, `WebFetch` or `web-fetch` agent call, and a `git log`, `git show`,
  `git blame`, `gh run` or `gh api` call on `/actions`, or a GitHub commit search.
- A log the guard cannot read refuses the modal, so a log format a Claude Code update changes shows
  as a refusal on the first modal.
- The second model reads the modal before it opens and refuses one breaking the rules above; its
  reason comes back to the session, which mends the modal and asks again. It answers a refusal when
  it receives no modal text.

## Why

- A question whose options skip the research, give the research's own cost in place of the code's
  speed and upkeep, name a product without saying what it is, or lean on terms of art cannot be
  answered from the modal. A note to the session does not hold that, so two checks do.
- The searches count only since Ivan's last typed message, the way a reviewed pull request's
  approval counts only for the code it saw.
- The second check is a model, since plain words, an explained product and an option's full
  account are judgments; Claude Code's hooks guide suggests a model-run check for such calls. Each
  option's good and bad is the form MADR's "good, because / bad, because" gives every option.
- A model's answers vary from run to run, so the check carries no test: a wrong refusal shows at
  once on the next question, and a wrong pass is no worse than no check.
