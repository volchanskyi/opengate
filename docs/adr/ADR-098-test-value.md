---
number: 98
title: A test asserts on the code that ships
---

# ADR-098 — A test asserts on the code that ships

## Context

A test file carried the browser's authentication middleware copied out of the
module beside it, twice, and asserted on the copy. Deleting the real
registration left both tests green, as did renaming the header. Every
technician's browser could have stopped sending its credential with nothing
going red.

Nothing else could see it. The file reported two passing tests. Coverage counted
the copy's lines as covered, because they ran.

The project's own hooks, skills and scripts carried about a hundred test files,
each feeding its script made-up input: a temporary repository, a stand-in
`kubectl` or `curl`, a JSON envelope on standard input. Such a test holds a
script to what it does today, so a wrong behaviour stays green. Each one also
needed a switch inside the script so its fake could stand in.

The test harnesses carried 674 unit tests, most of them of code that only hands
values along: flag reading, field copying, a parse with no branch in it. The
scanners asked for more: the TDD gate counted the k6 scripts and the server's
test kits as product code, Sonar wanted their new lines covered, and nightly
mutation testing changed harness code and scored the tests that missed it.

## Decision

**A test exercises the shipped module, never a copy of it.** A copy is correct
forever, because nobody edits it again.

**A test does not reshape production to be testable.** No export, factory or
seam that exists only so a test can reach something. Where a module is awkward,
the answer is a test approach that works against it as written — mock the
genuine third-party boundary and invoke the real code.

**A test puts back what it changed.** A global or prototype reassignment with no
restore makes every later test's result depend on what ran before it.

**A test asserts behaviour the product has.** Building a literal and asserting
the field you just set tests nothing. Nor does asserting what a documented
no-op returns, or that a third-party library works.

**No test for a hook, skill or script.** A script that misbehaves is fixed to
do what it was built for, and proven by running it for real in the gauntlet, a
nightly or a hand run. The switches a script carried only for a test's fake go
with the test. Three kinds of check stay, because they read what is real: a
check of the repository's workflows, charts, profiles, docs and code; a check
of the infrastructure's charts, alert rules and scrape configuration; and a
check's demonstration of its own logic. Product tests stand apart: the server,
the agent, the web console and the agent installer.

**A harness unit test covers complex harness code.** A unit test in a harness
folder calls a harness function with six or more paths through it, as PMAT counts
them, itself or through a helper in a test file. Five paths or fewer is glue and
goes untested: CRAP's line of 30, which Crap4j and NDepend use, holds such code
with no test at all. A test is judged by its own calls, since following calls
down links almost any test to some complex function through a shared name. A test
that reads committed files outside its folder, or the server binary's packages,
checks the repository and stays. The scanners that ask for tests skip the harness
folders; PMAT still grades their code.

**Assertion shape is not evidence of value, and grading by it deletes working
tests.** Measured against the nightly breakage report, files with the most
"weak-looking" assertions missed 5.8% of breakages and files with the fewest
missed 9.3% — the opposite of the expected direction. So a presence-only
assertion whose query pins a real string, a styling assertion where colour is
the signal, a page-structure walk, and a client constant pinned against an
external contract are all kept. A change that lowers what the suite catches is
not a cleanup.

## Consequences

The guard refuses only what the measurement supports: a test that never binds
the main export of the module it is named for, and an unrestored global. The
rest is prose a reviewer applies, deliberately, because a matcher cannot judge
it. The rule is written down in
[`test-value.md`](../../.claude/rules/test-value.md).

The write guard
([`pretooluse-write-guard.sh`](../../.claude/hooks/pretooluse-write-guard.sh))
refuses a new test of a hook, skill or script at write time. It reads the shell
syntax tree with the pinned `shfmt`, and judges only the lines a call adds, so a
kept check keeps its lines. Over the files this decision removed, it refuses 90
of 94 shell tests and all 14 Go tests; it passes all 92 kept checks. A test
that hands a script only arguments, or runs a workflow step's text, slips past
it and is left to the reviewer. The guard has no test of its own, by the same
decision. The shell-test runner keeps one check that applies to every test: a
test that leaves the repository changed fails.

[`harness-test-check.py`](../../scripts/harness-test-check.py) judges the Go
harness folders listed in [`harness-dirs.sh`](../../scripts/lib/harness-dirs.sh),
at write time through the write guard and over every test in the gauntlet. It
read 674 harness tests: 235 call complex harness code, 13 check the repository,
and the 426 others went, with three that ran the clean-up script on a stand-in
database. PMAT scores all nine folders in under a tenth of a second. The TDD gate
reads the harness folders as neither source nor test, Sonar and the Go coverage
floor read the server's test kits as test code, and the nightly mutation walk
excludes every harness folder.
