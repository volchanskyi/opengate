# Device list in pages, and each enrolment its own row

Status: draft. Every question is settled (2026-12-15); it is set active once the push and read-back fix lands.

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

## What is decided

- The device list returns pages of 100 with a marker for the next page. The server sorts, searches
  and filters. The console's grid loads the next page as the reader scrolls. Breeze RMM settled on
  the same shape for its device list (github.com/LanternOps/breeze discussion 742), and the
  investigation queue already pages this way
  ([ADR-077](../../docs/adr/ADR-077-investigations.md), `IncidentPage` in `api/openapi.yaml`).
- Each enrolment writes a row of its own. A token's use count is the number of its rows.
- Each change is measured on the kit, before and after, in the same session, from the same base
  commit. The numbers from runs older than that base are context only.
- Ivan's answers (modal, 2026-12-15):
  1. The list answers with a page object, `items` and `next_cursor`, as `IncidentPage` does. Every
     reader in the repository changes in the same commit.
  2. **Upgrade all agents** sends one push per build with no machine numbers. The server picks the
     caller's tenant's connected machines not on that build.
  3. A token with a limit is locked while its uses are counted, so its limit is exact. A token with
     no limit never locks.
  4. The spike's wave enrols its 1,500 machines again in commit 1, only if the kit run of commit 1
     step 5 meets the list's limits. The spike's token has no limit, so it never locks.

## Commit 1 — each enrolment its own row

Smaller, and it stands alone, so it lands first.

1. **Tests first.**
   - `server/internal/updater` Postgres test: an enrolment leaves a row naming the token and the
     machine it enrolled, and the token's use count is the number of those rows. It fails today:
     there is no such row.
   - Keep the probe test (an empty request uses nothing) and the exhausted-token test (410).
   - `server/tests/acceptance` Agent Deployment test: an administrator's token list shows the use
     count after two enrolments. It binds the chapter's use-count row.
2. **Migration `025_enrollment_uses`.**
   - Table `enrollment_uses`: `id`, `tenant_id`, `token_id` (deleted with its token), `device_id`
     (cleared when the machine is removed), `enrolled_at`. An index on `token_id`, and the tenant
     policy every tenant table carries.
   - Each existing use becomes a row with no machine named and the token's `created_at`, so every
     count and limit reads the same after the migration. `use_count` leaves `enrollment_tokens`.
   - The down migration puts `use_count` back from the rows and drops the table.
3. **Repository.**
   - `IncrementUseCount` becomes `RecordUse(ctx, tokenID, deviceID)`: one `INSERT` that takes the
     tenant from the token row. It touches no shared row.
   - The token list and the enrol read count the rows. The enrol read counts only for a token with
     a limit; a token with none reads no rows.
   - A token with a limit: `ReserveUse(ctx, tokenID)` locks the token's row, counts its uses, and
     refuses with `ErrExhausted` at the limit. Otherwise it writes a use naming no machine yet and
     returns its id. `NameUse(ctx, useID, deviceID)` names the machine once its certificate is
     issued, and `ReleaseUse(ctx, useID)` deletes the use when issuing fails.
   - A token with no limit takes no lock: `RecordUse(ctx, tokenID, deviceID)` writes its use after
     the certificate is issued.
4. **Handler.** `Enroll` in `server/internal/api/handlers_enrollment.go`:
   - a limited token reserves its use before the certificate is issued and answers 410 "token
     exhausted" when the reservation is refused; it names the machine after, or releases the use
     when issuing fails;
   - a token with no limit records its use after the certificate is issued, as today.
   - Tests first: twenty enrolments at once on a token of ten let in exactly ten, and the other ten
     answer 410; an issuing failure leaves the count where it was.
5. **Measure before the commit.** `run-spike.sh` with `DB_CPUS=0.35` and no `-enrol-first`, on
   the base commit and on the change.
   - Done when the use-count write leaves the top of the wave's statements, and the device list's
     p50 and p95 during the wave meet 100 ms and 300 ms.
   - A run that misses them stops the commit. The numbers go to Ivan in a modal.
6. **The agent answers a stop while its store opens** (Ivan, modal 2026-12-15).
   - `spawn_background` in `agent/crates/mesh-agent/src/main.rs` opens the local store on the
     main path before the stop request is read, and the open waits for the disk to confirm its
     writes. In the gauntlet of 2026-12-15, with 24 tests writing, it took over 5 s and
     `a_stop_request_while_the_server_is_unreachable_ends_the_agent` failed; 3 full reruns and 6
     runs alone passed.
   - The store opens on a worker thread while the agent waits on the open and the stop request at
     once. A stop that comes first ends the agent at once, with its background tasks stopped.
   - Test first, in `agent/crates/mesh-agent/tests/shutdown_test.rs`: a stop during a store open
     held slow by the test ends the agent within `STOP_LIMIT`. It fails on today's code.
7. **The spike leg enrols again.** Once step 5's run meets its limits:
   - `.github/workflows/perf-shapes.yml`: the spike row drops `install_first`, so its wave enrols
     its machines as a rollout does. The relay scenario keeps its 60 s wait for online machines.
   - [ADR-101](../../docs/adr/ADR-101-load-profiles-and-limits.md) and
     `docs/infrastructure/Non-Functional-Testing.md` say the spike's wave enrols, and why: no other
     leg enrols 50 machines a second, since the harness spreads every other climb over its phase.
   - Done when a hand run of `perf-shapes.yml` on the commit shows the spike's gates green.
8. **Docs.** `docs/architecture/Database.md` (the new table, `use_count` gone);
   `docs/product/Agent-Deployment.md` (the count is kept per enrolment);
   [ADR-004](../../docs/adr/ADR-004-mutual-tls-enrollment.md) gains a paragraph: a use is a row.
9. **Commit** with `Plan: .claude/plans/device-list-pages-and-enrolment-rows.md`.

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
     server holds a build. It rests on the push keeping to the caller's tenant, under "Found along
     the way".
5. **Everything else that reads the list.**
   - k6: the `device_list` journey reads the first page of one site, which is what a technician's
     grid asks for. Setup's `readFleet` reads every page.
   - `scripts/fault/network-drill.sh`: `fleet_online` asks for its prefix and `online`, and reads
     the first page's count. `device_row` reads `GET /api/v1/devices/{id}`.
   - e2e helpers and specs reading `/api/v1/devices`, and `fleet-stub.ts`, take the new shape.
   - Acceptance tests reading the list take the new shape.
6. **Measure before the commit.** `run-catchup.sh` at `CPUS=0.22`, `RECONNECT=true`, 4,000
   machines, on the base commit and on the change; then the spike as in commit 1.
   - Done when the list meets 100 ms p50 and 300 ms p95 at 4,000, and the command journey's p50
     and p95 do not rise.
   - A run that misses them stops the commit. The numbers go to Ivan in a modal.
7. **Docs.**
   - `docs/product/Fleet-and-Devices.md`: the list loads 100 at a time as the reader scrolls;
     search and filters run on the server.
   - `docs/product/Agent-Updates.md`: Upgrade all reaches the tenant's connected machines not on the
     newest build, and reports how many took it.
   - `docs/architecture/API-Reference.md`, `Database.md` (the index).
   - A new ADR: the device list is read in pages by position.
     [ADR-101](../../docs/adr/ADR-101-load-profiles-and-limits.md) says the `device_list` limits
     time the first page of a site.
   - `.claude/techdebt.md`: "Device-list filtering is client-side" is paid and leaves.
8. **Commit.** The plan leaves in this commit, and `.claude/phases.md` gains its row.

## Open questions

None. Ivan settled the last four in modals on 2026-12-15.

## Landing before this plan starts

One commit with `Plan: none`, Ivan's choice (modal, 2026-12-15):

- **The update push keeps to the caller's tenant.** `eligibleAgents` compared no tenant, so one
  MSP's administrator could push the newest build to another MSP's machines, named or not.
  `TestPushUpdate_ReachesOnlyTheCallersTenant` failed on that code and passes on the fix.
- **CI's cache read-back asks six times, 5 s apart.** Run 49371853258 failed at "Read the image
  package lists back" although GitHub had accepted the save 17 ms before the check asked.
- **cargo-nextest moves to 0.9.154,** the patch release fixing four advisories in what it is built
  from (cookie, eazip, quick-xml twice), found by the dependency check on 2026-12-15.
- **cross stays on its revision** and joins the parked dependency plan (Ivan, modal 2026-12-15).
