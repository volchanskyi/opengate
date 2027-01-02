# CI Pipeline

- [Triggers](#triggers)
- [Branches](#branches)
- [Job graph](#job-graph)
- [Jobs](#jobs)
- [Sequencing](#sequencing)
  - [Tool versions](#tool-versions)
  - [Generated API code](#generated-api-code)
- [Coverage](#coverage)
  - [Coverage badges](#coverage-badges)
- [Docker Hub pulls](#docker-hub-pulls)
- [SonarCloud](#sonarcloud)
  - [Running SonarCloud locally](#running-sonarcloud-locally)
- [Failure notifications](#failure-notifications)
- [Scheduled runs](#scheduled-runs)
- [Tags and changelog](#tags-and-changelog)
- [Releases](#releases)
- [Branch protection](#branch-protection)
- [Benchmark trend](#benchmark-trend)
- [Load-test trend](#load-test-trend)
- [Frontend performance](#frontend-performance)
  - [Bundle size](#bundle-size)
  - [Lighthouse](#lighthouse)
  - [Browser performance evidence](#browser-performance-evidence)
  - [PageSpeed Insights](#pagespeed-insights)
- [Dependabot](#dependabot)

## Triggers

Every push to `dev` and every pull request targeting `main` or `dev` runs the CI pipeline. CodeQL and security scanning run on every push and PR (no separate schedule). Load testing has its own scheduled workflow. A push to `main`, which the merge makes, runs the [SonarCloud analysis of `main`](#sonarcloud).

## Branches

```
dependabot/* PR ──► dev ──► main
human commits  ──► dev ──► main
                   (CI-gated, auto-merged)
```

- **`dev`** — primary development branch. Human commits land directly; Dependabot opens PRs against it. After all CI checks pass, the `merge-to-main` job forwards `dev` → `main`.
- **`main`** — stable branch. Receives code from `dev` only, via the automated `merge-to-main` job. Protected: requires 1 PR review for non-admin pushes; force-push and deletion disabled.
- **Dependabot** — PRs open against `dev` with the same gate any human commit clears, and every one waits for Ivan to merge it, since a version change is his call ([`tool-versions.md`](../../.claude/rules/tool-versions.md)).

## Job graph

```
                          CI Workflow
   push → dev   /  pull_request → main|dev
                   │
        ┌──────────┼──────────────────────────────────────┐
        ▼          ▼            ▼            ▼             ▼
      Rust         Go          Web            Security       CodeQL           parallel
      ├─ lint      ├─ lint     ├─ unit+build  ├─ govulncheck ├─ Go        YAML
      ├─ test      ├─ unit     ├─ integration ├─ cargo audit ├─ TypeScript ├─ actionlint
      │            └─ integration             └─ npm audit   └─ Rust
      └─ generate golden files
               │                ├─ bundle-size (size-limit, gated)
               ▼
        Golden verification     (needs Rust — consumes artifact)
               │
        Deploy API Docs         (needs web-unit, dev push only → gh-pages)
        SonarCloud Analysis     (needs Go unit + Rust test + Web unit)
        └─ downloads coverage artifacts from all 3 test jobs
               │
        E2E (Playwright)       (needs the agent binary)
        └─ docker-compose.test.yml → Playwright → Lighthouse CI → tear down
        Fuzz                   (parallel with E2E)
        └─ libFuzzer over every agent/fuzz target on a bounded run → run summary
               │
        Load Test (k6)         (dispatch/schedule only — not gated)
               │
               └─────────────── all gate jobs must pass ──────────────────┐
                                                                        ▼
                                                    Auto-merge dev → main
                                                    └─ Update coverage badge (only on push to dev)
                                                                        │
                                                                        ▼
                                                    Auto-tag release (needs merge-to-main)
                                                    └─ Conventional commits → semver bump → CHANGELOG.md + git tag

               └─────────────── any job fails (non-PR) ─────────────────┐
                                                                        ▼
                                                    Notify failure (needs all upstream jobs)
                                                    └─ Creates/updates GitHub Issue per failed job

        Benchmark Trends Workflow (nightly / workflow_dispatch)
        └─ Go + Rust benchmarks → VictoriaMetrics → Grafana Benchmark Trends

        Load-Test Workflow (scheduled / workflow_dispatch)
        └─ k6 + QUIC summary artifact → VM read-back gate → VictoriaMetrics → Telegram/fail-red

        E2E Performance Workflow (nightly / workflow_dispatch)
        └─ Playwright speed specs in Chromium over the shaped routers → Telegram unless green

        Build & Push Container Image Workflow
        (main push / CI success on dev)
                    │
                    ▼
              Build multi-arch → Push GHCR by digest → Scan → Cosign sign → SBOM attest → Tag
                    │
                    ▼
              CD Workflow (cd.yml)
              ├─ resolve-tag + cosign verify
              ├─ deploy-staging-k8s → Helm upgrade → smoke-test + Playwright via port-forward
              └─ deploy-production-k8s (environment approval) → ingress controller settings → Helm upgrade
                   → monitoring configuration → smoke tests (port-forward, public edge) → session helper check
```

## Jobs

The CI workflow jobs are grouped by concern:

| Group | Jobs | Purpose |
|-------|------|---------|
| **Rust** | `rust-lint`, `rust-test` | `cargo fmt` + clippy, nextest + golden file generation + llvm-cov coverage |
| **Go** | `go-lint`, `go-unit`, `go-integration` | `go vet` + OpenAPI codegen sync check, unit tests with coverage, QUIC integration tests |
| **Web** | `web-lint`, `web-unit`, `web-integration` | ESLint; unit/component tests (with v8 coverage) + Vite build; integration tests |
| **Bundle Size** | `web-bundle-size` | `size-limit` gzip budgets for first-paint JS, total JS, the charts chunk and CSS ([`web/.size-limit.json`](../../web/.size-limit.json)). Runs in parallel with other web jobs. |
| **API Docs** | `deploy-api-docs` | Deploys OpenAPI spec + Scalar viewer to gh-pages (dev push only) |
| **Config** | `config-lint` | the shell behavioural tests, including the [comment sweep](../../scripts/tests/check-comments.test.sh), actionlint, yamllint, `terraform fmt/validate`, tflint, `terraform test` (module invariants), output-sensitivity grep, gitleaks (L2), Hadolint Dockerfile policy (L4), Checkov (L4: terraform + dockerfile + github_actions, baseline at `.checkov.baseline`), Conftest+Rego custom policies (L5: compose images, action SHA-pinning), `docker compose config`, `caddy fmt/validate`, Trivy IaC scan, cross-config integration tests |
| **IaC gate** | `iac-gate` | Runs `terraform plan` on every commit / PR that touches `deploy/terraform/**`. Posts a sticky PR comment on PRs and writes the plan summary to the GitHub Job Summary on direct pushes. Blocks merge if a destroy targets a protected resource type. Bypass: `iac:approve-destroy` label on PR only — no bypass for direct pushes to `dev`. Wired into `merge-to-main.needs`. See [Infrastructure.md → IaC plan + destroy-blocklist gate](OCI-Terraform.md#plan-and-destroy-gate). |
| **Golden** | `golden` | Cross-language wire format verification (needs `rust-test` artifact) |
| **Security** | `security-audit` | govulncheck, cargo audit, npm audit, and the [dependency check](Security-and-Dependencies.md#dependency-fixes), which keeps its image package lists in a cache it reads back |
| **Image scan** | `image-scan` | Builds the server image and scans it with [`image-scan.sh`](../../scripts/image-scan.sh), the scan the image build runs before any tag; wired into `merge-to-main.needs` |
| **CodeQL** | `codeql-go`, `codeql-js`, `codeql-rust` | GitHub Code Scanning with `security-and-quality` queries |
| **SonarCloud** | `sonarcloud` | Static analysis + coverage aggregation via SonarSource scan action |
| **E2E** | `e2e` | Playwright end-to-end + Lighthouse CI audits via `docker-compose.test.yml` (needs `agent-binary`); the speed specs run nightly in [`e2e-performance.yml`](../../.github/workflows/e2e-performance.yml) |
| **Fuzz** | `fuzz` | libFuzzer over every [`agent/fuzz`](../../agent/fuzz) target on nightly Rust, beside `e2e`; the run summary lands in the job summary and a crash uploads `fuzz-artifacts` |
| **Load** | `load-test` | k6 HTTP/WS and QUIC load test workflow (scheduled/dispatchable; independent of merge gating) |
| **Merge** | `merge-to-main` | Auto-merge `dev` → `main` after the required upstream jobs in [`ci.yml`](../../.github/workflows/ci.yml) pass; updates Go/Rust/Web coverage badges on `dev` pushes |
| **Auto-tag** | `auto-tag` | Determines semver bump from conventional commits, generates Keep a Changelog entry, commits CHANGELOG.md, and pushes a git tag (triggers `release-agent.yml`) |
| **Notify** | `notify-failure` | Auto-creates GitHub Issues when any job fails (push/schedule/dispatch only — not PRs). One issue per failed job per branch, with error log excerpts. |

## Sequencing

The **golden verification** job is sequenced after Rust so the Go verifier always works against freshly generated fixtures — this prevents Rust ↔ Go wire-format drift from going undetected.

Pull requests execute every CI job except auto-merge/release automation. Benchmark
trends run in the separate scheduled/dispatchable
[`benchmark.yml`](../../.github/workflows/benchmark.yml) workflow.

### Tool versions

Every language-toolchain pin in the workflows floats. The Rust jobs ask
[`dtolnay/rust-toolchain`](../../.github/workflows/ci.yml) for `stable` — with
the `fuzz` job asking for `nightly` — and the
web jobs ask `actions/setup-node` for major `24`; each resolves to the newest
release at the moment the job runs. A workstation resolves the same pins once,
at install time, so it drifts behind CI by exactly as much as it has gone
without an update, and the gauntlet then measures a compiler that CI is not
running.

The gauntlet's prerequisite phase closes that gap before any check runs:
[`toolchain-parity.sh`](../../scripts/lib/toolchain-parity.sh) compares the
local Rust stable and nightly against `rustup check`, the Go toolchain in
`server/` against the `toolchain` directive in
[`go.mod`](../../server/go.mod), and the local Node against the newest release
of the major the workflows pin. Any mismatch stops the run and prints the
command that closes it. Go is the one pin that does not float —
[`ci-govulncheck-go-version.test.sh`](../../scripts/tests/ci-govulncheck-go-version.test.sh)
holds every exact `go-version` in the workflows equal to `go.mod`, and
`GOTOOLCHAIN=auto` makes a local `go` re-exec into that same version.

Everything that is not a language toolchain is pinned outright, in
[`tool-versions.sh`](../../scripts/lib/tool-versions.sh): the linters and
scanners, the mutation tools, the runner image each job names, and the jq the
scripts read JSON with. The install scripts provision from that manifest and CI
runs the same scripts through
[`setup-pinned-tools`](../../.github/actions/setup-pinned-tools), so neither side
can be on a tool the other is not.
[`tool-version-parity.test.sh`](../../scripts/tests/tool-version-parity.test.sh)
holds every workflow copy, and every shared action under
[`.github/actions`](../../.github/actions), equal to the manifest and refuses an
install that names no version at all, and a `cargo install` without `--locked`. Each row also names where its releases
come from, which the
[dependency check](Security-and-Dependencies.md#dependency-fixes) reads. The
workstation half is held the same
way: before any check runs, the gauntlet asks every pinned tool it runs for its
version through [`require-tool.sh`](../../scripts/require-tool.sh) and refuses a
drifted one with the command that installs the pin, and a pinned tool installed
from the command line at no version, `@latest` or another version is refused
before it runs. The one tool that must understand the Go
toolchain's own internals — the core reader the endurance run walks a heap with
— is proved against it by [`core-walk.yml`](../../.github/workflows/core-walk.yml)
whenever either pin moves and every night, beside the newest upstream reader so
that the patch the pinned one carries is removed the night upstream no longer
needs it ([ADR-119](../adr/ADR-119-finding-a-leak.md)). Each run writes a summary
([`core-walk-summarize.sh`](../../scripts/core-walk-summarize.sh)) opening with
the check's purpose, then its result, the Go version, whether the pinned reader
walked the dump, and whether the unpatched upstream reader can yet. Opening the encrypted
dump an endurance run uploads is in
[Non-Functional Testing](./Non-Functional-Testing.md#opening-a-soak-dump).

### Generated API code

The `go-lint` job in [`ci.yml`](../../.github/workflows/ci.yml) regenerates the Go server code from the OpenAPI spec with `oapi-codegen` and fails when the output differs from what is committed. `make verify-codegen` runs the same check locally over the Go and TypeScript output, against the staged copies, so generated files are staged before it runs.

## Coverage

All three language test jobs enforce a minimum line-coverage threshold — the build fails if coverage of production code drops below it. The enforced values and exclusion patterns are the `THRESHOLD` / `--fail-under-lines` settings in the coverage steps of [`ci.yml`](../../.github/workflows/ci.yml); the table below summarizes them (verify against that file):

| Language | Tool | Threshold | Exclusions | Output | Artifact |
|----------|------|-----------|------------|--------|----------|
| Go | `go test -coverprofile` | 80% line | `testutil/`, `openapi_gen.go` | `server/coverage.out` | `go-coverage` |
| Rust | `cargo-llvm-cov` | 80% line | `tests/` | `agent/lcov.info` | `rust-coverage` |
| TypeScript | `@vitest/coverage-v8` | 80% line | `coverage.exclude` in [`vitest.config.ts`](../../web/vitest.config.ts) | `web/coverage/lcov.info` | `web-coverage` |

### Coverage badges

The `merge-to-main` job updates three coverage badges on every successful `dev` push using `schneegans/dynamic-badges-action`. Each badge writes a JSON endpoint to a GitHub Gist, which `shields.io` renders as a dynamic badge in the README:

| Badge | Gist Filename |
|-------|---------------|
| Go Server Coverage | `opengate-coverage.json` |
| Rust Agent Coverage | `opengate-rust-coverage.json` |
| Web Client Coverage | `opengate-web-coverage.json` |

All three shade red → green across the `minColorRange` / `maxColorRange` span set
on the badge steps in [`ci.yml`](../../.github/workflows/ci.yml).

Each CI job posts a native Markdown summary (pass/fail counts, failed test names) to the GitHub Actions job summary tab for quick triage without digging into logs.
The Go unit and integration jobs also write each failure into the job log, with its output, as an
error annotation and a collapsed group
([`go-test-failures.sh`](../../scripts/go-test-failures.sh)): a failed test, a package that did
not build, and a package that failed with no test failing, such as one past its time limit, named
with the tests still running when it stopped.

## Docker Hub pulls

Jobs that start Docker Hub images first invoke the local
[`docker-hub-mirror` composite action](../../.github/actions/docker-hub-mirror/action.yml).
The action owns the daemon mirror configuration and optionally authenticates
the direct Docker Hub fallback when the repository credentials passed by the
workflows are available. Pull requests without secret access skip the login
step and retain the mirror plus anonymous fallback behavior.

The executable
[`docker-hub-mirror.test.sh`](../../scripts/tests/docker-hub-mirror.test.sh)
regression test enforces one canonical mirror definition, verifies the
composite precedes every covered image pull, and requires every consumer to
pass the optional credentials.

The performance stack pulls its images before it brings the stack up, through
[`perf-stack-pull.sh`](../../scripts/perf-stack-pull.sh): a refused or reset
connection is retried a bounded number of times with a doubling wait, and an
answer that will not change on a retry — an image that does not exist — fails at
once. Every step after a bring-up waits on it, so one lost pull is one error
rather than one per step.

## SonarCloud

The [`sonarcloud` job](../../.github/workflows/ci.yml) runs after Go unit, Rust
test, and Web test jobs complete. It downloads all three coverage artifacts
and runs the pinned SonarQube scan action against the full codebase. A scan
that reached SonarCloud and failed is the quality gate's verdict, and fails the
job as one. Only a scan that never reached SonarCloud, because the action could
not download the scanner, is retried through the Docker scanner image using the
shared Docker Hub pull protection; it runs as the runner's user and names the
branch or pull request the event carries. Both take their scanner from
[`tool-versions.sh`](../../scripts/lib/tool-versions.sh). The scan is skipped on
scheduled runs.

SonarCloud judges a change on `dev` against `main`, so
[`sonarcloud-main.yml`](../../.github/workflows/sonarcloud-main.yml) analyses
`main` after every merge, with the coverage reports of the CI run that tested
the merged commit. It stands apart from CI: the merge, the image build and the
deploy never wait on it.

The scan keeps its report in `.scannerwork/scanner-report/`, and
[`check-duplication`](../../scripts/check-duplication/) reads the repeated code
the scanner computed there for every file in the codebase, refusing any
production file whose repeated lines exceed 3% of its length. The quality
gate's own duplication condition counts only new code, and only lines it can
attribute to a commit; the reader counts every line of every file, so the CI
job and the [precommit gauntlet](../../scripts/precommit-gauntlet.sh) reach the
same verdict.

Configuration lives in `sonar-project.properties` at the repo root (organization: `volchanskyi`, project key: `volchanskyi`).

Quality gate thresholds (configured in the SonarCloud UI, Clean-as-You-Code model — all conditions apply to *new code* only):

| Metric | Condition | Value |
|--------|-----------|-------|
| Coverage on new code | ≥ | 80% |
| Reliability rating on new code | = | A |
| Security rating on new code | = | A |
| Maintainability rating on new code | = | A |
| Security hotspots reviewed on new code | = | 100% |
| Duplicated lines on new code | < | 3% |

The three rating conditions (Reliability / Security / Maintainability = A) implicitly forbid any new bugs, vulnerabilities, or code smells — any such issue flips the corresponding rating from A to worse and fails the gate. Overall project coverage is enforced separately by the per-language unit-test jobs (`Go Unit Tests`, `Rust Tests`, `Web Unit Tests`), each of which fails at < 80%. SonarCloud itself does not gate on overall coverage.

Gate enforcement is done with `-Dsonar.qualitygate.wait=true` on the scan action — the job polls SonarCloud until the gate resolves and fails the step if any condition is breached. A failed `sonarcloud` job blocks the auto-merge to `main`. SonarCloud.io itself is the authoritative console for findings; they are not mirrored into the GitHub Code Scanning tab (see [ADR-080](../adr/ADR-080-documentation.md) for why the SARIF upload was dropped).

### Running SonarCloud locally

The same SonarCloud scan that runs in CI can be executed locally using the `sonarsource/sonar-scanner-cli` Docker image, at the tag [`tool-versions.sh`](../../scripts/lib/tool-versions.sh) pins. This catches code smells, bugs, security hotspots, duplication, and coverage gate failures before pushing.

**Prerequisites:**
- Docker running
- `SONAR_TOKEN` — a SonarCloud User Token scoped to the `volchanskyi` organization. Generate one at sonarcloud.io/account/security. Set it via environment variable or in `.env` at the repo root (gitignored).

**Makefile targets:**

| Target | What it does | When to use |
|--------|-------------|-------------|
| `make sonar` | Generates all 3 coverage files, then scans a snapshot commit of the work tree | Before pushing — full CI parity |
| `make sonar-quick` | Runs the scanner without regenerating coverage | Quick check for code quality issues only |
| `make sonar-coverage` | Generates coverage files without running the scanner | When you only need coverage reports |

All targets reuse the existing `sonar-project.properties` configuration. The scanner runs with `-Dsonar.qualitygate.wait=true` and `-Dsonar.branch.name=dev`, matching CI behavior, and `make sonar` keeps the report for the repeated-code reader. Results appear on the SonarCloud dashboard under the `dev` branch analysis.

SonarCloud raises issues only on committed content, so [`sonar-scan.sh`](../../scripts/sonar-scan.sh) commits the work tree — uncommitted edits and new files included — into a throwaway snapshot on `HEAD`, checks it out in a temporary worktree, and scans that. The work tree, the index and `HEAD` are left as they were.

**Note:** The first run pulls the `sonarsource/sonar-scanner-cli` Docker image (~600 MB). Subsequent runs use the cached image. An active internet connection is required since the analysis runs against SonarCloud (not a local SonarQube instance).

## Failure notifications

The `notify-failure` job runs when any upstream job fails on `push`, `schedule`, or `workflow_dispatch` events (PR failures are excluded — those are expected WIP). It uses the `gh` CLI (no third-party actions) to create GitHub Issues with enough detail to triage without opening the Actions tab.

**Per-job issue creation:** Each failed job in a run produces its own issue, titled `CI failure on {branch} in {job_name}`. This lets engineers assign, track, and close failures independently per concern area.

**Deduplication:** Before creating an issue, the script searches for an open issue with the `ci-failure` label matching the same title. If found, it appends a comment with the new run details instead of creating a duplicate. This keeps recurring failures (e.g., flaky tests) consolidated in one thread.

**Issue body contents:**
- Workflow name, branch, commit link, trigger type, run URL
- Failed job name and step names
- Last 80 lines of the failed job's log output (ANSI codes stripped, wrapped in a collapsible `<details>` block)
- Body truncated to 60,000 chars with a link to the full run if the log is very large

**A log that cannot be read is reported, not omitted.** The issue outlives the
run's log retention, so it is the only place the reason survives. Two routes are
tried for each failed job — the per-job archive endpoint, then `gh run view
--log` — and if both are refused the body carries what each one answered and the
step exits non-zero, so the gap shows up in the run that has it rather than
months later in an issue nobody can act on.

**No auto-close on success:** Issues are not automatically closed when the job passes again. Engineers must manually close after investigation to prevent masking flaky tests.

## Scheduled runs

Every session begins by reviewing the timed runs nobody has written up, and the timed workflows
whose run never came, before any file changes
([`nightly-review.md`](../../.claude/rules/nightly-review.md)). The table is what that review checks a run
against. Each workflow's `cron:` is its schedule; GitHub starts a timed run hours late under load
and drops some without a failure. Every row also sends its night to Telegram from an `alert` job,
and the run's summary page holds the readings in plain words.

| Workflow | What it checks | What a good run leaves behind | Where to read it |
|---|---|---|---|
| [`benchmark.yml`](../../.github/workflows/benchmark.yml) | Go and Rust benchmarks run in turns with an anchor commit on one runner | `bench-*` and `benchmark-canonical-rows` artifacts; rows pushed to VictoriaMetrics; the regression gate job green | [Benchmark trend](#benchmark-trend); Grafana's Benchmark Trends dashboard |
| [`core-walk.yml`](../../.github/workflows/core-walk.yml) | The pinned reader walks a core the pinned toolchain wrote | the `core-walk` artifact holding what the reader said | the run summary |
| [`e2e-cross-browser.yml`](../../.github/workflows/e2e-cross-browser.yml) | The browser tests in Firefox, WebKit and Chromium | the `playwright-report-cross-browser` artifact, holding a failed attempt's trace beside its retry's; a `Runner` notice naming the processor | the Playwright report; the run's annotations |
| [`e2e-performance.yml`](../../.github/workflows/e2e-performance.yml) | Typing echo and download speed over Direct and through the server, at each line speed [`performance.spec.ts`](../../web/e2e/performance.spec.ts) names | one reading line per spec in the speed step's log; the `playwright-report-performance` artifact; or, when every try's runner had a refused processor, an alert naming the processors read | [Browser performance evidence](#browser-performance-evidence) |
| [`load-test.yml`](../../.github/workflows/load-test.yml) | k6 and a held QUIC fleet against staging, after proving staging runs the build under test | `loadtest-summary` and `loadtest-canonical-rows`; rows pushed; the regression gate green | [Load-test trend](#load-test-trend) |
| [`mutation.yml`](../../.github/workflows/mutation.yml) | Each mutation shard against its committed floor | an artifact per shard, `mutation-run-status` and `mutation-canonical-row`; completion and scores pushed; the score gate green | the run summary; [ADR-122](../adr/ADR-122-mutation-walk-and-legs.md) |
| [`network-drill.yml`](../../.github/workflows/network-drill.yml) | Four network faults against staging's two real machines | `netdrill-evidence` and `netdrill-summary`; rows pushed; the regression gate green | the run summary |
| [`perf-catchup.yml`](../../.github/workflows/perf-catchup.yml) | A returning fleet catching up at production's limits, on ARM, against [`catch-up.yaml`](../../load/profiles/catch-up.yaml) | the `perf-catch-up` bundle; the leg compared with its earlier nights and pushed; the performance gate green | the limits step's log; the run summary |
| [`perf-scaling.yml`](../../.github/workflows/perf-scaling.yml) | One load at each processor allowance [`scaling.yaml`](../../load/profiles/scaling.yaml) names | a `perf-scaling-*` bundle per allowance; the curve published; rows pushed; the gate green | the run summary |
| [`perf-shapes.yml`](../../.github/workflows/perf-shapes.yml) | The busy morning, the burst, the spike and the breakpoint ladder, each against its profile under [`load/profiles/`](../../load/profiles/) | `perf-peak`, `perf-burst`, `perf-spike` and `perf-breakpoint` bundles; rows pushed; the gate green | each leg's limits step; the run summary |
| [`perf-volume.yml`](../../.github/workflows/perf-volume.yml) | The fleet sizes the `volume-*` profiles name | a `perf-volume-*` bundle per size; the curve published; rows pushed; the gate green | the run summary |
| [`pmat-trend.yml`](../../.github/workflows/pmat-trend.yml) | The PMAT repository score and debt grade, day over day | `pmat-canonical-row`; the row pushed; the code-quality gate green | the run summary; [ADR-019](../adr/ADR-019-pmat-quality-overlay.md) |
| [`soak.yml`](../../.github/workflows/soak.yml) | Hours of churn against [`soak.yaml`](../../load/profiles/soak.yaml), weekly | the `soak-bundle` and the encrypted `soak-dump`; compared with the weeks before and pushed; the endurance gate green | the run summary; [ADR-119](../adr/ADR-119-finding-a-leak.md) |
| [`terraform-drift.yml`](../../.github/workflows/terraform-drift.yml) | Cloud resources against the Terraform state, and the cluster's monitoring and ingress settings against this commit | the drift summary pushed (drift artifacts only when something drifted); the configuration applied and read back; the drift gate green | the run summary; [ADR-123](../adr/ADR-123-alert-delivery.md) |

## Tags and changelog

After `merge-to-main` succeeds, the `auto-tag` job analyzes the merged conventional commits to determine the appropriate semver bump:

| Commit Pattern | Bump |
|----------------|------|
| `BREAKING CHANGE` in body or `!:` in subject | Major |
| `feat(scope): ...` | Minor |
| `fix(scope): ...` | Patch |
| `ci:`, `docs:`, `style:`, `refactor:`, `test:` | Skip (no tag) |

The job then:

1. **Generates a changelog entry** in [Keep a Changelog](https://keepachangelog.com/) format, categorizing commits into Added (feat), Fixed (fix), and Changed (refactor/perf) sections
2. **Commits** `CHANGELOG.md` with `[skip ci]` to prevent infinite loops
3. **Tags** the commit with the new version (e.g., `v0.2.0`)
4. **Pushes** using `SYNC_TOKEN` (PAT) so the tag push triggers downstream workflows like `release-agent.yml`

**Idempotency:** If the tag already exists (e.g., re-run), the job exits cleanly without error.

**Concurrency:** Uses `concurrency: { group: auto-tag, cancel-in-progress: false }` to serialize tag operations, preventing race conditions from concurrent merges.

## Releases

A `v*` tag triggers [`release-agent.yml`](../../.github/workflows/release-agent.yml),
which cross-builds the agent binaries and publishes a GitHub Release. It is
**path-gated**: [`release-agent-gate.sh`](../../scripts/release-agent-gate.sh)
diffs the tag against the previous `v*` tag and, when nothing under `agent/`
changed, skips the build and publishes no Release — so `/releases/latest` keeps
pointing at the most recent binaries-bearing release, and no agent is offered an
update to a binary identical to the one it is running. The tag itself still
exists as a git ref for `build-image.yml` and the changelog. A
`workflow_dispatch` run names its own tag and takes the same gate. What the agent
does with the manifest it is offered is in
[Agent Updates](../product/Agent-Updates.md).

## Branch protection

Both branches are protected. `dev` is governed by a **repository ruleset**.

| Branch | Mechanism | Rules |
|--------|-----------|-------|
| `main` | Branch protection rule | No force pushes, no deletion. Every gate job required as a status check — pushes are blocked until every check passes. `merge-to-main` CI job is the only authorized writer. |
| `dev` | Ruleset: **CI Gate** | Every gate job as a required status check; no deletion; no force pushes. Repository admins bypass all rules (enables direct pushes for development). |

Three properties of the **CI Gate** ruleset are worth stating outright:
- **Bypass actors:** Repository admins can push directly without passing status checks. A ruleset names its bypass actors explicitly, so who may skip the gate is readable from the rule itself.
- **`merge-to-main`** uses a Fine-grained PAT (`SYNC_TOKEN` secret) instead of `GITHUB_TOKEN`. On a personal repo, `github-actions[bot]` cannot be added as a ruleset bypass actor — only the admin role can bypass. The PAT authenticates as the repo owner, who has the admin bypass.
- **Code Scanning required tools:** CodeQL only. SonarCloud is not a Code Scanning tool because `SonarSource/sonarqube-scan-action` does not upload SARIF to GitHub Code Scanning for pull_request refs (only for push events to `dev`) — leaving every Dependabot PR `BLOCKED` waiting for SARIF that never arrived. SonarCloud's quality gate is still enforced via the `SonarCloud Analysis` required status check (which posts a regular PR check, not a Code Scanning entry). CodeQL stays as a Code Scanning required tool because it uploads SARIF correctly for both branches and PRs.

## Benchmark trend

[`benchmark.yml`](../../.github/workflows/benchmark.yml) runs Go and Rust benchmarks on a
nightly schedule and by `workflow_dispatch`:

- **Go benchmarks** — `testing.B` + `-benchmem` at the runner's own processor count:
  protocol codec, cert signing, handshake, alert admission and relay forwarding.
- **Rust benchmarks** — every Criterion suite in `mesh-protocol`, `mesh-agent-core` and
  `edge-tsdb`: codec, direct link and send limit, Edge Sentinel, and the local metrics store.

Each language's job checks out the anchor commit
[`benchmarks/baseline.json`](../../benchmarks/baseline.json) names beside tonight's and runs
the whole suite at the two in turns on its one runner, each side's Go turns against a database
of its own ([`benchmark-anchor.sh`](../../scripts/benchmark-anchor.sh)); a refused turn prints
the suite's own output. The job records the runner's
processor model and the time the host took back in its summary. A run by hand may name
another anchor commit through its `anchor` input, which checks unchanged code against itself
for noise. The gauntlet holds every
commit's Go allocations to the same baseline at the same processor count, and its Rust
benchmark names to the baseline's both ways
([`benchmark-local-check.sh`](../../scripts/benchmark-local-check.sh)), so an allocation
regression or a renamed benchmark fails the commit rather than the night after it merges.

The workflow publishes canonical rows to VictoriaMetrics through
[`scripts/benchmark-vm-push.sh`](../../scripts/benchmark-vm-push.sh) and hard-gates
regressions in two ways, by metric class:

- **Deterministic allocation metrics** (`allocs/op`, `bytes/op`) are gated against the
  committed baseline at ±2% — the same code yields the same count, so a small fixed
  tolerance never false-fires.
- **Machine-dependent `ns/op`** is judged by the `compare` job: `benchstat` compares
  tonight's turns with the anchor's, and a slowdown fails the night when it is
  significant and past the limit, so the machine cancels out. A benchmark the baseline
  names that tonight did not run fails it too; one absent at the anchor is reported
  until the anchor moves, and the anchor moves only by a commit accepting a change
  ([ADR-088](../adr/ADR-088-benchmarks-measure-the-code.md)).
- **A row with a `history_from` date** ignores the allocation nights before it, and is
  reported without a limit until three CI nights exist after it; then its allocations
  are held to those nights' median. That is how an allocation count is re-baselined on
  purpose.

All benchmark trends are also rendered in Grafana's **Benchmark Trends** dashboard.

## Load-test trend

[`load-test.yml`](../../.github/workflows/load-test.yml) runs the staging k6 and
QUIC load scenarios on its own schedule and by `workflow_dispatch`; it is not in
the `merge-to-main` gate graph. The run job uploads the canonical summary rows
alongside the raw k6 exports, and the publish job reads the VictoriaMetrics
window baseline through
[`scripts/loadtest-regression-check.sh`](../../scripts/loadtest-regression-check.sh),
pushes the current rows through
[`scripts/loadtest-vm-push.sh`](../../scripts/loadtest-vm-push.sh), and sends
Telegram on regression. A separate `gate` job then fails the workflow red for an
audit trail.

The publish job reports only whether the trend was published; the gate job
carries the regression verdict, so a red run says which of the two went wrong. The
benchmark and mutation trend workflows are split the same way. Both jobs run after
a failed night and stop on a cancel, and the alert job, which outlives a cancel,
names it ([ADR-129](../adr/ADR-129-workflow-verdicts-and-inputs.md)). No scheduled job
names a GitHub environment: an environment with no person to approve it can hold a
job waiting with no limit, so only `staging` and `production`, which a person
approves, are named
([`ci-cd-determinism.test.sh`](../../scripts/tests/ci-cd-determinism.test.sh)).

The regression semantics are recorded in
[ADR-038](../adr/ADR-038-ci-trend-store.md). In short: latency and rps
are evaluated per `{source, scenario, phase}` against the median of recent nights
plus absolute limits, error rate has hard ceilings and is judged against the same
window, p99 is advisory-only, and missing VM history or transport failure does not
create a false red.

The four performance domains —
[`perf-scaling.yml`](../../.github/workflows/perf-scaling.yml),
[`perf-volume.yml`](../../.github/workflows/perf-volume.yml),
[`perf-shapes.yml`](../../.github/workflows/perf-shapes.yml) and
[`perf-catchup.yml`](../../.github/workflows/perf-catchup.yml), each running its
legs through [`perf-leg.yml`](../../.github/workflows/perf-leg.yml) and its night
through [`perf-trend.yml`](../../.github/workflows/perf-trend.yml) — and the
endurance run ([`soak.yml`](../../.github/workflows/soak.yml)) follow the same
shape. A leg runs its one job as jobs `try-1` to `try-4` of
[`perf-leg.yml`](../../.github/workflows/perf-leg.yml), whose step after
the checkout reads the runner's processor
([`runner-processor.sh`](../../scripts/runner-processor.sh)); on a refused one the
try skips every later step and the leg asks for a fresh runner, and a leg whose
every try was refused leaves a `perf-skipped-<leg>` record that the trend lists on
its summary page and in its alert
([ADR-107](../adr/ADR-107-where-a-run-happens.md)). The run's first job records
when it began, a publish job pushes each leg's
readings through [`perf-vm-push.sh`](../../scripts/perf-vm-push.sh) and compares
them with their own nights on the same chip through
[`perf-regression-check.sh`](../../scripts/perf-regression-check.sh), writing
each series against its nights into the job's summary, and a `gate` job reads the
publish job's result. A held leg's tail past its line is pushed flagged and left
out of later windows, so one slow night never moves the median the next is judged
by, and the leg fails only when it is past its line on two of its last three
nights. The server's and database's levels past one and a half times their median
read over and fail nothing; a breakpoint holding fewer machines than its median,
judged up to one server's fleet, fails the night, and so does a scaling rung that misses the ordinary sign-in
promise on a chip where most of its nights kept it. Each sample's workload label
carries the profile's name, load version and digest; nights are matched by name
and version, so a profile whose limits changed keeps its nights, and a change in
what a leg offers, which raises the version
([`profile-load-version.test.sh`](../../scripts/tests/profile-load-version.test.sh)),
starts a fresh window. Every leg, a failed one
included, also records what the runner did — its processor model, processor steal
and the server container's throttling counters, or that the server stopped, with
the exit code, whether it was killed for memory and when, and its last log lines
beside the bundle
([`perf-runner-record.sh`](../../scripts/perf-runner-record.sh)) — so a slow night
says whether the machine or the code was slow, and its samples carry the processor
model as a `processor` label. Each run writes a summary table of every limit
beside its reading ([ADR-101](../adr/ADR-101-load-profiles-and-limits.md)).

## Frontend performance

Four tools monitor frontend performance at different layers:

### Bundle size

The `web-bundle-size` job uses [size-limit](https://github.com/ai/size-limit) with the `@size-limit/file` plugin to enforce gzip size limits. The budgets and their current numbers live in [`web/.size-limit.json`](../../web/.size-limit.json).

Four budgets are measured, and they answer different questions:

| Budget | What it bounds |
|--------|----------------|
| Initial JS | The entry chunk — what a browser downloads before first paint |
| All app JS | Every chunk except charts — the whole weight the app can ever ask for |
| Charts chunk | The lazy uPlot chunk, so the chart engine's cost is an explicit line |
| CSS bundle | The stylesheet |

The two JS budgets move in opposite directions when a route is split out of the
entry chunk: first paint falls, and the total rises slightly on the new chunk's
overhead. That is the trade working as intended — splitting is rewarded by the
budget that measures what a user waits for.

This is a **gate job** — a size regression blocks merge-to-main. A size report table is written to the GitHub Actions step summary.

### Lighthouse

After Playwright tests pass, [Lighthouse CI](https://github.com/GoogleChrome/lighthouse-ci) audits `http://localhost:8080/login` (3 runs, desktop preset, no throttling). Configuration: `web/.lighthouserc.json`.

| Category | Threshold | Action |
|----------|-----------|--------|
| Performance | ≥ 70 | **warn** (CI runner variance) |
| Accessibility | ≥ 90 | **error** (hard fail) |
| Best Practices | ≥ 90 | **error** (hard fail) |
| CLS | ≤ 0.1 | **error** |
| FCP | ≤ 3000ms | **warn** |
| LCP | ≤ 4000ms | **warn** |
| TBT | ≤ 500ms | **warn** |

Results are uploaded as the `lighthouse-results` artifact and a score summary is added to the step summary.

### Browser performance evidence

Lighthouse and bundle-size evidence stays per-run: Lighthouse uploads the
`lighthouse-results` artifact from the `e2e` job, and bundle size uploads the
`bundle-size-report` artifact from the `web-bundle-size` job.

The browser speed specs — typing echo and download rate over the stack's shaped
routers, and the page's memory through a long download — run nightly and on
dispatch in [`e2e-performance.yml`](../../.github/workflows/e2e-performance.yml),
in Chromium alone, and alert when the run does not pass. The specs run as tries
on a runner whose processor is permitted, read against a list of their own
([`refused-processors.sh`](../../scripts/lib/refused-processors.sh)), asking for a
fresh runner after a refused one, and a night whose every runner was refused
alerts that it was skipped ([ADR-107](../adr/ADR-107-where-a-run-happens.md)). Each spec records its
readings beside their limits; each download over Direct also records the
processor its agent's container and its browser used while the rate was read,
so a slow night says which side was busy. And
[`e2e-summarize.sh`](../../scripts/e2e-summarize.sh) writes them into the run's
summary from Playwright's JSON report; the cross-browser nightly writes its
per-browser counts, failures and retries the same way.

### PageSpeed Insights

PageSpeed Insights is not part of the current CD workflow. Browser performance
evidence comes from Lighthouse CI in the `e2e` job and the bundle-size gate in
`web-bundle-size`. If PageSpeed is reintroduced, document the workflow step and
secret in [`cd.yml`](../../.github/workflows/cd.yml) at the same time.

## Dependabot

Dependabot PRs target `dev` directly — same target a human contributor would use. The flow:

1. Dependabot opens a grouped PR against `dev` (one PR per ecosystem)
2. CI runs on the PR (`pull_request` trigger — the same gate jobs as a human PR)
3. Ivan reviews and merges it; no workflow merges a pull request
   ([`tool-version-parity.test.sh`](../../scripts/tests/tool-version-parity.test.sh) holds the
   workflows to that).
4. Once merged into `dev`, the next CI run on the `dev` push fires `merge-to-main`, forwarding the commit to `main` — same as any human commit.

Grouping configuration in [`.github/dependabot.yml`](../../.github/dependabot.yml) batches all updates per ecosystem into a single PR.
