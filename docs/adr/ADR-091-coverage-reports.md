---
number: 91
title: Coverage reports and the guards that read them
---

# ADR-091 — Coverage reports and the guards that read them

## Context

`cargo llvm-cov` names every file by its absolute path on the machine that ran
it. Every scanner reads the tree from inside a container mounted somewhere else,
so those paths matched no indexed file and the coverage was dropped without a
word. No Rust file had ever carried a coverage figure, for the life of the
project, while two 80% jobs passed against that same report.

## Decision

**The report is rewritten into the coordinates of whatever reads it, and then
asked whether it worked.**
[`rust-lcov-relativize.sh`](../../scripts/rust-lcov-relativize.sh) fails on a
report that still names an absolute path and on one that names no source at
all. The rewrite is not the guard; the read-back is.

**The list of what goes unmeasured has one shape everywhere it is written** —
the scanner configuration, the per-language jobs, and the target that generates
the report. A path exempt in all of them is checked by nothing, and that had
already happened. They are
[`sonar-project.properties`](../../sonar-project.properties)'s
`sonar.coverage.exclusions` (the new-code gate), the per-language 80% jobs in
[`ci.yml`](../../.github/workflows/ci.yml), and the
[`Makefile`](../../Makefile)'s `sonar-coverage` target, which writes the report
the gate reads.

**Exclusions are re-earned, not inherited.** Four carve-outs were deleted rather
than moved, because the code had gained a harness since.

## Consequences

Coverage exclusions carry a justification each and name files rather than
directories.
