# Device list in pages, and each enrolment its own row

Status: active. Commit 1 is coded and measured; its enrolling-wave check moves to commit 2 (modal 2026-12-15).

## Why

Ivan's decisions (modal, 2026-12-14): page the device list, and count each enrolment separately.
Both are measured on the workstation kit before they land.

### The device list grows with the fleet

The workstation kit ran the catch-up walk on a 0.22-processor server shaped like the N2 runner, with
`-reconnect` on (`~/.cache/opengate/catchup-ab`, runs `n2-79b-1000`, `n2-79b-2000`, `n2-79b`):

| Machines | Arrival | List p50 / p95 | Command p50 / p95 | List share of the server |
|---|---|---|---|---|
| 1,000 | 30 s | 3 / 98 ms | 3 / 119 ms | 9-14% |
| 2,000 | 42 s | 95 / 296 ms | 105 / 494 ms | 20-22% |
| 4,000 | 2 m 47 s | 1.6 / 6.0 s | 5.2 / 11.6 s | 35-41% |

- The list's limits are 100 ms p50 and 300 ms p95 (`load/profiles/catch-up.yaml`, `spike.yaml`).
- One list call returns a whole site: about 670 machines at 4,000. Per row the server spends its
  time scanning (18.5%), writing JSON (12.4%) and reading the capabilities (5.7%).
- Every open device grid asks again every 15 s
  (`DEVICE_LIST_POLL_MS` in `web/src/features/devices/DeviceList.tsx`).
- The server answers about 4,000 machines at 0.25 processor
  ([ADR-131](../../docs/adr/ADR-131-sign-in-line.md)). Production's Ampere Altra is slower than
  N2, so production cannot keep the list's limits at 4,000 today.

### A mass rollout queues on one database row

Every enrolment adds one to its token's `use_count` with an `UPDATE` of the same row
(`IncrementUseCount` in `server/internal/updater/postgres.go`). The spike's wave enrols 1,500
machines in 30 s. On the kit with the database at 0.35 processor (run `spike-db035`):

- that update was the costliest statement of the wave: 1,577 calls, 15.1 ms each, 23.8 s in all;
- the device list's p50 was 1.9 s and its p95 15 s;
- with the fleet installed first (run `spike-db035-installed`), the list's p50 was 3 ms.

A customer's rollout therefore stalls every technician on the server. The spike leg installs its
fleet first since 562ce135, so no nightly sees this today.

### What else the wave spends the database on

At one database processor (runs `c1-cost-enrol`, `c1-cost-installed`, 2026-12-15) the enrolling
wave runs about 13,800 more transactions than an installed one: enrolment about 4,700 (3 a
machine), and the harness filing each arriving machine under a customer and a site about 9,000.
At 0.35 all 25 server connections stay taken through the wave, so a technician's list request
waits behind machine work for a connection.

## What is decided

- The device list returns pages of 100 with a marker for the next page. The server sorts, searches
  and filters. The console's grid loads the next page as the reader scrolls. Breeze RMM settled on
  the same shape for its device list (github.com/LanternOps/breeze discussion 742), and the
  investigation queue already pages this way
  ([ADR-077](../../docs/adr/ADR-077-investigations.md), `IncidentPage` in `api/openapi.yaml`).
- Each enrolment writes a row of its own. A token's use count is the number of its rows.
- Each change is measured on the kit, before and after, in the same session, from the same base
  commit. The numbers from runs older than that base are context only.
- Ivan's answers (modals, 2026-12-15):
  1. The list answers with a page object, `items` and `next_cursor`, as `IncidentPage` does. Every
     reader in the repository changes in the same commit.
  2. **Upgrade all agents** sends one push per build with no machine numbers. The server picks the
     caller's tenant's connected machines not on that build.
  3. A token with a limit is locked while its uses are counted, so its limit is exact. A token with
     no limit never locks.
  4. The spike's wave enrols its 1,500 machines again only once a kit run meets the list's limits.
     The spike's tokens have no limit, so they never lock.
  5. Find enrolment's database cost before landing; the findings are in step 8.
  6. **The console keeps spare connections.** Database work that is not a signed-in technician's
     request takes one of 20 places before it takes a connection, so 5 of the 25 always serve the
     console. One test: a console request gets a connection while machine work holds all 20.
  7. **An enrolment token names its customer and site**, so a machine lands there at its first
     sign-in and nothing files it. Netdata's claim names its rooms, NinjaOne's installer its
     organization and location, Breeze's key its site. A test: a machine lands in its token's site
     and never in another tenant's.
  8. The token's customer and site fold into commit 1.
  9. **A token's customer is required and its site optional.** Existing tokens take their tenant's
     default customer. A deleted site is cleared from its tokens, which keep their customer, as a
     deleted site is cleared from its machines. A deleted customer deletes its tokens, as it erases
     its machines.
  10. **Every leg mints one token per site, and the harness's filing goes.** Each machine enrols
      with its site's token. The filing's two calls a machine leave every leg.
  11. A first sign-in reads its token's customer and site **through the machine's use row**, so
      `enrollment_uses.device_id` gains an index.
  12. Commit 1's rerun missed the list's limits (step 8), so **commit 1 lands with the spike still
      installing first**, and the enrolling spike's check moves to commit 2's measure step. The
      list's limits no longer gate commit 1.
  13. **The repository timing helpers live in one package**, `server/internal/observe`, which the
      device and updater timing wrappers share. The architecture lint declares it importing nothing
      of the project's, as `bufpool` is (step 12).
  14. **The web lockfile takes the semver patches** for GHSA-rfgr-cjwv-66j6, 7.8.6 and 6.3.2, and
      dependency-cruiser moves to 18.9.1, whose exact pin is semver 7.8.6 (step 13).
  15. **The token-in-log rule leaves the timing helpers alone.** `observe.Call` and `observe.Call0`
      take an operation name, a metric label, so the Go rule skips those two calls (step 12).

## Commit 1 — each enrolment its own row, placed by its token

Smaller than commit 2, and it stands alone, so it lands first.

1. **Tests first.** Done.
   - `server/internal/updater` Postgres test: an enrolment leaves a row naming the token and the
     machine it enrolled, and the token's use count is the number of those rows.
   - Keep the probe test (an empty request uses nothing) and the exhausted-token test (410).
   - `server/tests/acceptance` Agent Deployment test: an administrator's token list shows the use
     count after two enrolments. It binds the chapter's use-count row.
2. **Migration `025_enrollment_uses`.** Done.
   - Table `enrollment_uses`: `id`, `tenant_id`, `token_id` (deleted with its token), `device_id`
     (cleared when the machine is removed), `enrolled_at`. An index on `token_id`, and the tenant
     policy every tenant table carries.
   - Each existing use becomes a row with no machine named and the token's `created_at`, so every
     count and limit reads the same after the migration. `use_count` leaves `enrollment_tokens`.
   - The down migration puts `use_count` back from the rows and drops the table.
3. **Repository.** Done.
   - `RecordUse(ctx, tokenID, deviceID)`: one `INSERT` that takes the tenant from the token row. It
     touches no shared row.
   - The token list and the enrol read count the rows. The enrol read counts only for a token with
     a limit; a token with none reads no rows.
   - A token with a limit: `ReserveUse(ctx, tokenID)` locks the token's row, counts its uses, and
     refuses with `ErrExhausted` at the limit. Otherwise it writes a use naming no machine yet and
     returns its id. `NameUse(ctx, useID, deviceID)` names the machine once its certificate is
     issued, and `ReleaseUse(ctx, useID)` deletes the use when issuing fails.
   - A token with no limit takes no lock: `RecordUse` writes its use after the certificate is
     issued.
4. **Handler.** Done. `Enroll` in `server/internal/api/handlers_enrollment.go`:
   - a limited token reserves its use before the certificate is issued and answers 410 "token
     exhausted" when the reservation is refused; it names the machine after, or releases the use
     when issuing fails;
   - a token with no limit records its use after the certificate is issued.
   - Tests: twenty enrolments at once on a token of ten let in exactly ten, and the other ten
     answer 410; an issuing failure leaves the count where it was.
5. **The token names its customer and site.** Done.
   - Tests first, each failing before the change:
     - `server/internal/updater` Postgres test: a token created for a customer and one of its
       sites lists both; deleting the site leaves the token its customer with no site; deleting
       the customer deletes the token.
     - `server/internal/api` test: creating a token with no customer answers 400, and so do a
       customer of another tenant and a site of another customer.
     - `server/tests/acceptance` Agent Deployment test: a machine enrolled with a token naming a
       customer and a site appears in that site at its first sign-in. It binds the chapter's line
       "filed under the site the enrollment resolved to".
     - `server/internal/device` Postgres test: a first sign-in whose use row sits in another
       tenant reads nothing from it, and the machine lands in its own tenant's default customer.
     - `web/src/features/agent-setup/EnrollmentTokenForm.test.tsx`: **Create** stays disabled
       until a customer is picked; the site picker lists only the picked customer's sites; the
       request carries `organization_id` and `site_id`; the token list names each token's customer
       and site.
   - Migration 025 also gives `enrollment_tokens` an `organization_id` (required, deleting the
     customer deletes the token) and a `site_id` (optional; the pair references
     `sites (organization_id, id)` and deleting the site clears `site_id` alone). Existing tokens
     take their tenant's default customer; a token whose tenant has no customer could place no
     machine and is deleted. `enrollment_uses` gains an index on `device_id`. The down migration
     drops both columns and the index.
   - API (`api/openapi.yaml`, then both generators): `CreateEnrollmentTokenRequest` requires
     `organization_id` and takes an optional `site_id`; `EnrollmentToken` carries both; creating a
     token answers 400 for a missing or unknown customer, or a site outside it. `Organization`
     carries `is_default`, so a script finds the default customer.
   - Repository: the token's create reads the customer and the site under the caller's tenant and
     inserts nothing when either is not there, since a foreign key check ignores the tenant policy.
   - Sign-in (`server/internal/device/postgres_sign_in.go`): a sign-in that finds no row for the
     machine reads its use row's token, under the tenant the sign-in already set, and writes the
     token's customer and site into the new row. A reconnect reads no use row.
   - Console: `EnrollmentTokenForm` gains a customer picker, required, and a site picker of that
     customer's sites, optional; the token list shows each token's customer and site. The
     **Agent Settings** token form takes the same pickers, shared in
     `web/src/components/TokenPlace.tsx`.
   - Every other caller that mints a token sends the default customer, read from
     `GET /api/v1/organizations`: `.github/workflows/cd.yml`, `.github/workflows/network-drill.yml`,
     `deploy/scripts/e2e-stack-up.sh`, `web/e2e/helpers/machine-lifecycle.ts`, and the api and
     acceptance tests' token helpers. `scripts/tests/cd-workflow.test.sh` and
     `e2e-stack-machines.test.sh` still find the steps they read.
   - Done when the tests above pass, and `make e2e` passes with the helper's new request.
6. **The console keeps spare connections.** Done.
   - Test first, `server/internal/dbtx`: on a pool of 25, twenty machine transactions held open
     leave a twenty-first waiting, while a console request's transaction commits within 1 s. It
     failed before the change, since the twenty-first took a connection.
   - `dbtx` gains `WithConsole(ctx)`, set beside `WithTenant` by the bearer and the session-cookie
     middlewares in `server/internal/api`, and `Hold(ctx, db)`, which waits for one of the pool's
     places and returns its release. The places are the pool's open-connection limit less 5; a pool
     of 5 or fewer has no places to keep, so nothing waits. A wait ends with its context.
   - `Scoped` holds a place for work without the console mark. So do the database calls outside
     it that are not a technician's request: `certledger` `Record` and `writeSeen`, the
     `inventory` `Replace` connection, and the `lifecycle` and `certledger` timer jobs.
   - Done when the test passes, and the step 8 rerun reads the connection waits falling from the
     base's 19,502 s to 1,125 s.
7. **The harness places machines with site tokens.** Done.
   - `server/tests/loadtest/fixture_build.go`: the fixture mints one token per site, naming the
     customer and the site, and one naming the customer alone for a customer with no site; each
     has no limit and the run deletes them all. A machine's index picks its customer and site as
     the filing picked them, and the machine enrols with that site's token.
   - `filing.go`, `FileDevice`, `FileDevices`, `filerFor` and the bundle's `filed_devices` and
     `filing_refusals` go, with every reader of them. The run prints `Estate filed`, which
     `scripts/loadtest-quic-incluster.sh` and `scripts/loadtest-k6-alongside.sh` wait for, once
     the first phase's level of machines has signed in (`estate_ready.go`).
   - The load-test kit holds no unit test; the kit runs of step 8 and the nightly legs prove it.
   - Done when a kit run's machines all sit in their sites with no filing call among the wave's
     statements.
8. **Measure before the commit.** Done. `run-spike.sh` with `DB_CPUS=0.35` and no
   `-enrol-first`, on the base commit 4ea38173 (`tree-c1-base`, which files) and on the change
   (site tokens, no filing). Stop `opengate-vm-test` first, since it holds port 8428.
   - Done when the use-count write leaves the top of the wave's statements, and the rerun's
     numbers are written up below. The list's limits during the wave decide only the spike's
     enrolling wave, which decision 12 moves to commit 2.
   - The first runs (`c1-base`, `c1-change`, 2026-12-15): the use-count write fell from 28.8 s to
     4.5 s in the wave, and the list read 2.7 s p50 and 18.6 s p95 on the change (2.3 s and 21.8 s
     on the base). The database sat at its 0.35 processor through the wave and all 25 server
     connections stayed taken; the installed fleet's wave used 13.6% and never waited.
   - Findings of the cost runs (`c1-cost-enrol`, `c1-cost-installed` at `DB_CPUS=1.0`; `c1-waits`
     at 0.35 with `sample-waits.sh`, all in `~/.cache/opengate/catchup-ab/runs`):
     - at one database processor the enrolling wave meets the list's limits: 33.7 / 133 ms
       (installed first 3.8 / 79 ms); the database averaged 55.6% against 29.8%;
     - a first install's own statements cost about 4.6 ms, the filing 3.5 ms a machine; the use-row
       insert is the largest own statement at 1.49 ms;
     - at 0.35 the 25 connections stay taken (16,089 waits, 20,469 s waited); Postgres shows almost
       no lock or multixact waits: about 12 connections sit in open transactions waiting for the
       server's next statement and about 2 run. Dropping foreign keys and raising Postgres 17's
       multixact buffers are ruled out by that sample.
   - The rerun (`c2-base` on 4ea38173, `c2-change` on the work tree, 2026-12-15), during the wave:

     | | Base | Change | Limit |
     |---|---|---|---|
     | Device list p50 / p95 | 2,097 / 20,891 ms | 2,004 / 21,301 ms | 100 / 300 ms |
     | Use-count write, the wave's top statement | 27.5 s | use-row insert, 6.0 s | |
     | Connection waits, wave and recovery | 19,502 s | 1,125 s | |

     The database sat at its 0.35 processor through the whole 40 s wave in both runs, so a
     technician's request now finds a connection and waits for the processor. The list missed its
     limits; decision 12 is Ivan's answer.
9. **The agent answers a stop while its store opens** (Ivan, modal 2026-12-15). Done.
   - `spawn_background` in `agent/crates/mesh-agent/src/main.rs` opened the local store on the
     main path before the stop request was read, and the open waits for the disk to confirm its
     writes. In the gauntlet of 2026-12-15, with 24 tests writing, it took over 5 s and
     `a_stop_request_while_the_server_is_unreachable_ends_the_agent` failed.
   - `open_store_unless_stopped` in `main.rs` runs the store's open on a worker thread and waits on
     the open and the stop request at once. A stop that comes first ends the agent at once: it
     logs "background tasks stopped" with no task started, and exits 0.
   - A unit test of `open_store_unless_stopped`: an open the test's closure holds for 10 s and a
     stop sent at once return within 1 s with no store.
10. **Commit messages are checked** (Ivan, modals 2026-12-15). Done.
    - `.claude/rules/git.md` has a "Commit messages" section; `scripts/check-comments` has a
      `message` mode applying the `link`, `date`, `history` and `person` rules and the
      `attribution` and `other-commit` codes; `.claude/hooks/pretooluse-git-commit-guard.sh` hands
      it the message and refuses with each code and phrase found.
    - Done when this commit's own message passes, and a hand run of the mode on a message holding
      "Ivan's call", "run 49371853258" and "the next commit" names `attribution`, `link` and
      `other-commit`.
11. **Docs.** Done.
    - `docs/architecture/Database.md`: the use table with its machine index, `use_count` gone, and
      the token's customer and site columns.
    - `docs/product/Agent-Deployment.md`: the count is kept per enrolment; step 1 picks the
      token's customer and site, and says what a deleted site or customer does to it.
    - `docs/architecture/API-Reference.md`: the token's fields and `is_default`.
    - [ADR-004](../../docs/adr/ADR-004-mutual-tls-enrollment.md): a use is a row, and a first
      sign-in takes its customer and site from its token through the use row.
    - [ADR-014](../../docs/adr/ADR-014-postgresql.md): part of the pool is kept for technicians'
      requests, and why.
    - `docs/infrastructure/Non-Functional-Testing.md`, `docs/product/Agent-Updates.md` and
      `docs/product/Tenancy-and-Access.md`: the harness places each machine with its site's token,
      and a token form picks the customer and site.
    - [ADR-101](../../docs/adr/ADR-101-load-profiles-and-limits.md): the spike installs first
      because an enrolling wave holds the database at its processor limit.
12. **One timing package** (Ivan, modal 2026-12-15). Done.
    - `server/internal/observe` holds `Observer`, `Call0` and `Call`, which time a repository call
      and report it. `server/internal/device/instrumented.go` and
      `server/internal/updater/instrumented.go` call them, so no timing helper is copied.
    - `server/.go-arch-lint.yml` declares `observe` importing nothing of the project's and lets
      `device` and `update` depend on it. `scripts/lib/mutation-shards.sh` lists it in
      `go-domain-persistence`.
    - A test of `observe`: a call is reported under its name with whether it succeeded.
    - `policy/semgrep/secrets/token-leak-log.yaml`: the Go rule leaves `observe.Call` and
      `observe.Call0` alone, since their text argument is the operation's metric label. The gate
      flagged `updater.Enrollment.GetByToken`.
    - Done when `go-arch-lint check` and the pen-test gate pass, and the gauntlet's repeated-code
      check finds no file above 3%.
13. **The semver advisory** (Ivan, modals 2026-12-15). Done.
    - `web/package-lock.json`: `semver` 7.8.6, and 6.3.2 under `eslint-plugin-react-hooks`.
    - `web/package.json`: `dependency-cruiser` ^18.9.1, since 18.4.0 pins semver 7.8.5 exactly.
    - Done when the gauntlet's dependency check names no patch-fixed advisory and
      `scripts/depcruise-check.sh` passes.
14. **Commit** with `Plan: .claude/plans/device-list-pages-and-enrolment-rows.md`, after
    `/refactor` and a full gauntlet pass; the message passes the check of step 10.

## Commit 2 — the device list in pages

1. **Tests first.**
   - `server/tests/acceptance/fleet_and_devices_test.go`: a customer with 250 machines reads 100,
     100 and 50, in hostname order, each page naming the next; a search and the online filter
     narrow on the server; another tenant's machines never appear on any page.
   - `server/internal/device` Postgres test: the page after a marker starts after it, across
     machines of the same hostname. The tenant clause test keeps failing when the clause is dropped.
   - `web/src/features/devices/DeviceList.test.tsx`: the grid asks for the next page near the end
     of what it holds; typing a search sends it to the server; a dashboard link sends its filter.
2. **API** (`api/openapi.yaml`, then both generators).
   - `GET /api/v1/devices` takes `cursor`, `limit` (default 100, at most 500), `q`, `status`
     (`online`, `offline`), `maintenance` and `health`, beside today's `organization_id`, `site_id`
     and `without_site`.
   - The answer is `DevicePage`: `items`, and `next_cursor` while more follow, as `IncidentPage`
     is. A first page carries two counts: the machines matching the request, and the machines in
     the picked customer and site. The search bar keeps "N of M" from them.
3. **Server.**
   - One fixed statement with every filter as an optional parameter. It sorts by hostname, then by
     machine number, and starts after the marker. It replaces today's six statements.
   - `q` matches hostname or operating system, ignoring case, as the console does today.
   - `health` reads the tenant's shared anomaly reading (`anomalyRates`, kept for 30 s) and pages
     within the machines in that band. `unknown` pages over the machines with no reading.
   - Migration `026_devices_by_hostname`: an index on tenant, hostname and machine number.
4. **Console.**
   - The store holds the pages read so far. Scrolling near the end reads the next page.
   - Search, a filter, a site or a customer change starts again from the first page.
   - The 15 s refresh reads again the pages loaded so far, from the first. A grid nobody scrolled
     reads one page.
   - The host pickers for rules and investigations (`pick-list-store.ts`) read every page once, as
     they read the whole list today. They are opened by hand and never refreshed on a timer.
   - **Upgrade all agents** sends one `POST /api/v1/updates/push` per build the server holds, with
     no machine numbers, and reports the machines each push reached. The button shows while the
     server holds a build. The push keeps to the caller's tenant (`eligibleAgents` in
     `server/internal/api/handlers_updates.go`).
5. **Everything else that reads the list.**
   - k6: the `device_list` journey reads the first page of one site, which is what a technician's
     grid asks for. Setup's `readFleet` reads every page.
   - `scripts/fault/network-drill.sh`: `fleet_online` asks for its prefix and `online`, and reads
     the first page's count. `device_row` reads `GET /api/v1/devices/{id}`.
   - e2e helpers and specs reading `/api/v1/devices`, and `fleet-stub.ts`, take the new shape.
   - Acceptance tests reading the list take the new shape.
6. **Measure before the commit.** `run-catchup.sh` at `CPUS=0.22`, `RECONNECT=true`, 4,000
   machines, on the base commit and on the change; then `run-spike.sh` at `DB_CPUS=0.35` with no
   `-enrol-first`, on the base commit and on the change.
   - Done when the list meets 100 ms p50 and 300 ms p95 at 4,000, and the command journey's p50
     and p95 do not rise.
   - The catch-up run missing them stops the commit. The numbers go to Ivan in a modal.
   - The enrolling spike's list p50 and p95 during the wave decide step 7.
7. **The spike leg enrols again.** Only once step 6's enrolling spike meets the list's limits:
   - `.github/workflows/perf-shapes.yml`: the spike row drops `install_first`, so its wave enrols
     its machines as a rollout does. The relay scenario keeps its 60 s wait for online machines.
   - [ADR-101](../../docs/adr/ADR-101-load-profiles-and-limits.md) and
     `docs/infrastructure/Non-Functional-Testing.md` say the spike's wave enrols, and why: no
     other leg enrols 50 machines a second, since the harness spreads every other climb over its
     phase.
   - Done when a hand run of `perf-shapes.yml` on the commit shows the spike's gates green.
   - A run that misses the limits leaves `install_first` in place, and the numbers go to Ivan in
     the step 6 modal.
8. **Docs.**
   - `docs/product/Fleet-and-Devices.md`: the list loads 100 at a time as the reader scrolls;
     search and filters run on the server.
   - `docs/product/Agent-Updates.md`: Upgrade all reaches the tenant's connected machines not on the
     newest build, and reports how many took it.
   - `docs/architecture/API-Reference.md`, `Database.md` (the index).
   - A new ADR, `docs/adr/ADR-132-device-list-pages.md` with its `.claude/decisions.md` row: the
     device list is read in pages by position.
     [ADR-101](../../docs/adr/ADR-101-load-profiles-and-limits.md) says the `device_list` limits
     time the first page of a site.
   - `.claude/techdebt.md`: "Device-list filtering is client-side" is paid and leaves.
9. **Commit.** The plan leaves in this commit, and `.claude/phases.md` gains its row. The message
   passes the check commit 1 adds.
