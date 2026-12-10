# Test Value — A Test Asserts On The Code That Ships

**Enforced by:**
[`.claude/hooks/pretooluse-test-value-guard.sh`](../hooks/pretooluse-test-value-guard.sh)
(write time) and
[`scripts/tests/test-value.test.sh`](../../scripts/tests/test-value.test.sh)
(gauntlet shell-tests step), both over
[`scripts/test-value-check.sh`](../../scripts/test-value-check.sh), and
[`.claude/hooks/pretooluse-write-guard.sh`](../hooks/pretooluse-write-guard.sh)
(a test of a hook, skill or script), and
[`scripts/harness-test-check.py`](../../scripts/harness-test-check.py) (a harness unit
test of glue: the write guard and the gauntlet). **No bypass.**

Companion to [`tests-determinism.md`](tests-determinism.md), which governs
whether a test runs. This governs what it runs against.

## The rules

### A test exercises the shipped module, never a copy of it

- Production code is not copied into a test file and asserted on.

### A test must not drive production code

- No export, factory or seam exists only so a test can reach it.
- Mock a genuine third-party boundary, capture what the module registers at
  load, and invoke the real code.
- The one sanctioned seam is the fault-injection substitution point, supplied at
  test time rather than compiled into the shipped binary
  ([ADR-055](../../docs/adr/ADR-055-fault-injection.md)).

### A test leaves the environment as it found it

- A global or prototype reassignment is restored in a `try`/`finally`, an
  `afterEach` or an `afterAll`.
- A shell test leaves the repository as it found it.
  [`shell-quality.sh test`](../../scripts/shell-quality.sh) fails one that
  changes, adds or deletes a file.
- Reference shape: `web/src/features/devices/DeviceList.test.tsx`.

### A test asserts behaviour the product has

Two classes are deleted on sight:

- **A test of the test** — building a literal and asserting the field just set;
  a store's "initial state" test asserting a literal equals itself; a
  compile-time trait check whose body cannot fail at runtime.
- **A test of behaviour that does not exist** — pinning a documented no-op, or
  asserting a third-party library's own behaviour.

### No test for a hook, skill or script

- A hook, skill or script that misbehaves is fixed to do what it was built for.
  A test that pins what it does today keeps a wrong behaviour green.
- No test runs a hook, skill or script on made-up input: a temporary
  directory, a stand-in command on `PATH`, a value written into the test, or
  input piped in. The Go checkers under `scripts/` are scripts.
- A check that reads the real repository stays: workflows, charts, profiles,
  docs and code. So does a check's demonstration of its own logic.
- A check of the infrastructure itself stays: charts, alert rules, scrape
  configuration. A script that runs the infrastructure handles its own edge
  cases.
- A script is proven by running it for real: in the gauntlet, a nightly or a
  hand run.
- A switch a script carries only so a test can swap in a fake goes with the
  test.
- Product tests stand apart from this rule: `server/`, `agent/`, `web/` and the
  agent installer's test. The harness folders follow the next rule.

### A harness unit test covers complex harness code

- The test harness and automation folders are listed once, in
  [`harness-dirs.sh`](../../scripts/lib/harness-dirs.sh).
- A unit test there calls a harness function with six or more paths through it, as
  PMAT counts them, itself or through a helper in a test file. Five paths or fewer is
  glue, and glue goes untested: it sits inside CRAP's line of 30 with no test at all.
- A test that reads committed files outside its own folder, or the server binary's
  packages, checks the repository and stays: the shipped binary's dependencies, the
  agent's and the protocol's files.
- A test under `server/tests/` tests the product or the infrastructure it runs on:
  the acceptance and integration tiers, what the shipped binary carries, and a live
  VictoriaMetrics. A test of a test tool's own code, or of its own constants, goes.
- The load-test kit, `server/tests/loadtest`, `storeprobe` and `cpubench`, holds no
  unit test at all. The nightly legs that run it prove it, as a script is proven by
  running it: a fault in how it drives load or reads a run shows as a red or empty leg.
- The scanners that ask for tests skip these folders. The TDD gate reads them as
  neither source nor test. Sonar and the Go coverage floor read the server's test
  kits as test code. Nightly mutation testing leaves them out. PMAT grades them as
  any code.
- The check reads Go. The other harness folders hold no unit tests.

### A fake of an outside tool behaves as the tool does on the point under test

A fake that is kinder than the tool passes code the tool fails. The fake holds
the tool's behaviour on the point its test is about.

The fake is written from the tool's documented or observed behaviour, and the
test fails against today's code before the fix.

## What is deliberately not banned

Assertion shape is not evidence of value, measured against the nightly breakage
report in [ADR-098](../../docs/adr/ADR-098-test-value.md).

None of the following is refused, and removing them is a regression:

- A presence-only assertion whose query pins a literal string or an accessible
  name.
- A styling assertion where colour is the product signal.
- A page-structure walk — `closest('li')` to scope an assertion to one row,
  `container.querySelector('script')` + `toBeNull` to assert an injected tag
  rendered as characters.
- A `*_does_not_panic` test on a real path. `NullServiceLifecycle` and
  `NullInput` are selected at runtime on a machine without systemd.
- A seam test pinning a client constant against an external contract.

A change that lowers the caught-rate is not a cleanup.

## What the hook refuses

Over web test files, judged on the content the tool call would produce:

1. **A test that never binds the primary export of the module it is named for.**
   A test beside `foo.ts` binds `foo`'s own export (`foo`, or the camel-case of
   a hyphenated name), by name or through a namespace import. A module with no
   export of that name is out of scope.
2. **A global or prototype reassignment with no restore**, where a restore is an
   assignment to the same target inside a `finally`, an `afterEach` or an
   `afterAll`.

## What the write guard refuses

Under `scripts/`, `deploy/`, `.github/`, `.claude/` and `load/`:

1. **A Go, Python or JavaScript test file.** It sits beside the hook, skill or
   script it would exercise.
2. **A shell test whose added lines run a hook, skill or script on made-up
   input.** A run names a file under `scripts/`, `deploy/scripts/`,
   `deploy/router/`, `.github/scripts/`, `.github/actions/`, `.claude/hooks/`,
   `.claude/skills/` or `load/k6/` as the command or as an argument to one
   that is no reader. Made-up input is a temporary directory or a stand-in
   `PATH` anywhere in the file, or a written-out value, a pipe or a
   here-document on the run itself.

Lines already in the file are left alone, so a kept check keeps its lines. The
guard has no test of its own. A test that hands a script only arguments, or runs
a workflow step's text, is left to the reviewer.

In the Go harness folders of [`harness-dirs.sh`](../../scripts/lib/harness-dirs.sh):

3. **A test the write adds or changes that calls only glue**, as
   [`harness-test-check.py`](../../scripts/harness-test-check.py) judges it. The
   gauntlet runs the same check over every harness test, so a test whose code a
   refactor made simple is named too.
4. **Any Go test file in the load-test kit**: `server/tests/loadtest`, `storeprobe`
   and `cpubench`. The gauntlet's run of the same check names one written there by
   other means.

Everything else above is applied by the reviewer, not matched by a script.

Exemptions live in `ALLOWLIST_PRIMARY_EXPORT` in
[`test-value-check.sh`](../../scripts/test-value-check.sh), each with a comment
naming the defect it covers. The sweep fails on an entry whose file now passes.

## Proving the suite still fails when the code is broken

Each of these must fail a named test; one that stays green is a gap to close:

- stop the byte-unit ladder at GB, and a 3 TB fileserver reads "1024 GB";
- bind disk *free* where disk *total* belongs;
- drop a repository query's tenant clause;
- return 200 with an empty body where a log pull should refuse with 403;
- stop incrementing an enrolment token's use count;
- invert the maintenance-window check.
