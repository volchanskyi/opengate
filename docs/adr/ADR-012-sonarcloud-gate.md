---
number: 12
title: The SonarCloud gate blocks the merge
---

# ADR-012 — The SonarCloud gate blocks the merge

## Context

Per-language thresholds alone miss what SonarCloud measures and `go test -cover`
does not — duplication, cognitive complexity, security hotspots. In GitHub Code
Scanning, fingerprint matching treated dismissed findings as already seen and
kept new ones invisible.

## Decision

A required CI job aggregates coverage from the Go, Rust and web test jobs, runs
the pinned scanner over the whole codebase, and waits for the quality gate to
resolve. Findings live in the SonarCloud console.

The gate's conditions apply to new code only: coverage at or above 80%, an A
rating for reliability, security and maintainability, every new security hotspot
reviewed, and duplication under 3%.

Overall coverage is held separately, by each language's own test job failing
below 80%. So two independent layers together hold both the whole codebase and each change to it, even though
the gate itself only measures the change.

Repeated code is held the same way. The scan keeps its report, and every
production file in the codebase must hold at most 3% repeated lines, read from
the scanner's own result
([ADR-125](ADR-125-comments-and-repeated-code.md)). The scanner is pinned
in the [tool-version manifest](../../scripts/lib/tool-versions.sh).

CI reads the gate's own answer. A CI scan that reached SonarCloud leaves
`.scannerwork/report-task.txt`, so its failure is the gate's verdict and fails
the job as one; only a scan that never reached SonarCloud hands over to the
Docker fallback, which runs as the runner's user and names the branch or pull
request from the event.
[`sonarcloud-main.yml`](../../.github/workflows/sonarcloud-main.yml) analyses
`main` after every merge, with the coverage of the CI run that tested it, so
`dev` is compared against the code that shipped; it gates nothing.

## Consequences

Running SonarCloud as a hard gate forces fixes on `dev` rather than letting them
pile up on `main`.
