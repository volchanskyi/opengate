# TDD Mandate

**Enforced by:** [`.claude/hooks/pretooluse-tdd-gate.sh`](../hooks/pretooluse-tdd-gate.sh), [`.claude/hooks/pretooluse-bash-source-write-guard.sh`](../hooks/pretooluse-bash-source-write-guard.sh), [`.claude/hooks/pretooluse-git-commit-guard.sh`](../hooks/pretooluse-git-commit-guard.sh). **No bypass.**

Write failing tests FIRST. Then implement. Then refactor.

Test both scenarios: positive cases and error handling.

## How the gate works

- The first `Write`/`Edit`/`MultiEdit` of a source file on a branch is blocked
  until at least one test-file change of the product or its infrastructure exists
  on that branch — committed, staged, unstaged, or untracked.
- Once such a test change exists on the branch, the gate is silent for the rest of
  the branch's life.
- The gate judges only files inside the project, and reads the project's branch
  whatever directory the shell stands in.
- The mandate covers the product and the infrastructure it runs on: `server/`,
  `agent/`, `web/` and `deploy/`. Scripts, workflows, hooks, skills and the k6 scripts
  are neither source nor test, so the gate asks no test of them, and a change to
  their tests opens it for nothing.
- Playwright's specs, fixtures and config, and Vitest's config and setup file, are the product's
  own tests: the gate reads them as tests and asks no test of them.
- The harness folders of [`harness-dirs.sh`](../../scripts/lib/harness-dirs.sh) are
  neither source nor test either
  ([`test-value.md`](test-value.md#a-harness-unit-test-covers-complex-harness-code)).
- Classifier: [`scripts/tdd-check.sh`](../../scripts/tdd-check.sh).

## Worked examples

Each example ends in the commit order of [`refactor.md`](refactor.md#the-order).

### New feature

```
1. Edit  server/internal/api/handlers_test.go     # add failing test
2. Edit  server/internal/api/handlers.go          # gate now silent
3. (iterate)
```

### Bug fix

```
1. Edit  server/internal/api/handlers_test.go    # add failing regression test
2. Edit  server/internal/api/handlers.go         # fix; gate silent
```

### Pure refactor

Tests pass before AND after. To touch the source, first touch the covering test
— strengthen an assertion, or add a `// covers …` annotation exercising the
behavior the refactor preserves.

```
1. Edit  server/internal/relay/relay_test.go     # strengthen assertion
2. Edit  server/internal/relay/relay.go          # refactor; gate silent
3. (run tests; confirm green)
```

### Rust unit tests

Rust keeps a module's unit tests inside the file they cover, so the classifier
reads the diff: a change whose every touched line falls at or after the file's
own `#[cfg(test)]` attribute is a test change. A file changed above that line as
well is a source change. Rust's alone — Go and TypeScript keep their tests in
files of their own.

### Generated code

Files matching `openapi_gen.go`, `*_gen.go`, and `*.pb.go` are excluded from the
source classifier. Running the generator via `Bash` and committing the output
requires no prior test edit. Hand-editing generated files is discouraged — they
are overwritten on the next regeneration.
