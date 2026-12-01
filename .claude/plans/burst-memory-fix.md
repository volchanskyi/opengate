# The burst's memory fix, and the minutes its inventories take

Status: active. Every point is settled with Ivan (modals and messages, 2026-11-27 to 2026-11-30); commit 2 landed in ee5c4233, steps 14 to 18 are built and checked on dev (step 17's four runs set `discoveryStoresAtOnce` to 4), and commit 3 follows the tests, `/refactor` and the gauntlet, with React Router 8.5.3 and cross-spawn 7.1.2 taken for its web audit.

Split out of `catch-up-waits-for-sign-ins.md` as its step 1 (Ivan, modal, 2026-11-27), so a commit
can name an active plan while that plan's later steps wait on readings.

Two numbers in this plan come from runs, each by a fixed rule stated in full where it is used, so
neither is a choice left to the work: `discoveryStoresAtOnce` (step 17's rule over its four
workstation runs; 1 until those runs) and `burst.yaml`'s `inventory_all_seconds` limit (step 19's
rule over the ARM hand-run on commit 3).

## Why

- The ARM burst leg (4,000 machines return at production's limits, then each sends a 1 MiB
  inventory) had its server killed for memory every night from 13506f53 (2026-11-20), before
  storing any inventory: 46041730159 on 2026-11-27, exit 137, inventory_sent 0.
- The workstation rehearsal of the burst profile at production's limits (0.25 processor, 384 MiB,
  heap profiles every 5 s) found where it went: at the return's end the 4,000 connections held
  128 MB live, and then quic-go held the inventory data it had accepted and the server had not read
  (a 512 KiB window a connection), which the read allowance never counts.
- With the receive budget in (c7be3be6) the server stays up, but stores 1.6 inventories a second
  on the ARM runner and keeps 71.6% of live readings within 5 s (limit 0.99): step 8 found why.
- Where live readings wait (step 11b, 2026-11-28): every machine sends everything on one stream, in
  order, and every frame reserves its length from the read allowance, a `semaphore.Weighted` that
  serves waiters strictly in arrival order. With all 4,000 inventories sent at once, the server read
  no live reading for 12 minutes; when the inventories ran out the parked minutes overflowed the
  writer's 4 MiB live queue. VictoriaMetrics and Postgres were idle, not slow.
- The nights on commit 1's code read the same rows: 46163498266 (2026-11-28) and 46282682589
  (2026-11-29, job 141408201694) showed 0 log pages, a live share of 0.671 and 0.644, and 3,869 and
  3,808 of 4,000 inventories stored. The night on commit 2's code, 46503358911 (2026-11-30), read
  0 log pages, a live share of 0.625 and 3,693 stored.
- Why the log pages read 0 every night since 2026-11-20 (step 13): the burst's one log-page
  technician signs up through `/api/v1/auth/register` as an ordinary account, and
  `GetDeviceLogs` serves administrators only, so every page is refused at once with 403 "admin
  access required" before any machine is asked.
- The network drill's "did not start" alert never reaches Telegram: its alert step reads only the
  publish job's result, which is success on a night that measured nothing, so a night refused by
  the staging check reports "No alert sent" (46475125589 on 2026-11-30, 45219138544 on
  2026-11-23). `network-drill.test.sh` feeds the step a `failure` no real night reports.
- Every agent start sends the machine's whole list again: the agent keeps the last list's
  fingerprint only in memory (`edge_sentinel/mod.rs`), so an agent update, reboot or crash sends up
  to 1 MiB per machine even when nothing changed.

## Decided (Ivan, modals and messages, 2026-11-27 to 2026-12-01)

- **Fix: a shared budget.** Each machine connection opens with a 16 KiB window (stream and
  connection) and grows, to at most 1 MiB, only by drawing on one budget for the whole server, 5% of
  Go's memory limit like the read allowance, handed back when the connection closes.
- **The inventory promise is the pace measured, written down by one rule** (Ivan, modal,
  2026-11-27): `burst.yaml`'s `inventory_all_seconds` limit is the `inventory_stored_all_seconds`
  the ARM burst leg reads on commit 3's hand-run (step 19), rounded up to the next whole minute
  (1,234 s becomes 1,260 s), and it blocks.
- **The minutes are a measurement of the harness**, read the way it reads the last machine coming
  online: the harness asks the server for its stored count every 5 s through the inventory phase
  and keeps the seconds from the phase's start until that count first reaches the phase's machines.
- **The harness waits as the agent does:** a 90 s idle limit and a check-in every 30 s, the agent's
  own (`IDLE_TIMEOUT_SECS`, `KEEP_ALIVE_SECS` in `agent/crates/mesh-agent/src/client_tls.rs`).
- **The burst's log pages are answered:** its machines start with `-answer-log-pulls` (Ivan,
  modal, 2026-11-28). The existing `k6/journeys/log-page` `requests` limit already fails a night
  that shows no page, so no new test is added.
- **The burst's log-page technician is an administrator** (Ivan, modal, 2026-11-30): before the
  walk the fixture's administrator adds it to the administrators' group and it signs in again,
  the way a person given the right to read a machine's raw log is. Chosen over opening raw logs to
  every account. No new test: the blocking `requests` limit fails a night with no page.
- **The network drill alerts on every night it did not start or finish** (Ivan, modal,
  2026-11-30): its alert step reads the drill job's own result and its not-started reason before
  deciding there is nothing to report, in commit 3. The existing alert check in
  `network-drill.test.sh` is fed the publish job's real `success`, so it fails on today's code; no
  new test.
- **The store loads an inventory through COPY** (Ivan, modal, 2026-11-28), Postgres's bulk-load
  command, which streams rows in small pieces, in place of one statement carrying eight arrays.
  Chosen over one JSON document per inventory and over setting Go's processor count to one.
- **A test holds the store's memory:** storing one 2,000-package inventory at the harness's full
  field width takes at most 1 MiB, read as the writer's allocation test reads it (Ivan, same
  modal: the nightly reads minutes on a chip that varies, so copies creeping back would pass
  unnoticed).
- **Downloads take HTTPS only** (Ivan, modal, 2026-11-28): curl's `--proto '=https'` on the k6
  downloads in `perf-leg-try.yml`, `load-test.yml` and `soak.yml` and in `scripts/lib/download.sh`,
  in commit 2, with no new check. curl's `--proto` also binds redirects, so `--location` stays.
- **The agent takes `ed25519-dalek` 3.0.0** (Ivan, modal, 2026-11-29), in commit 2: RUSTSEC-2026-0620
  (curve25519-dalek 4.1.3's AVX-512 backend) is fixed only in curve25519-dalek 5.1.0, which
  `ed25519-dalek` 3 pulls. The existing signature tests in `mesh-agent-core/src/update.rs` (good,
  tampered, wrong key, bad hex) cover it, so no new test is added.
- **The server sets the pace of inventories** (Ivan, modal, 2026-11-29), reversing 2026-11-27's
  "every machine keeps sending at once": a machine with a new inventory first sends a small message
  saying so; the server lets a few machines send at a time and tells the rest to ask again later.
  Machines without the new capability send as today. Chosen over a random start on the machine
  (Tactical RMM's way) and over a second stream or paged inventories. Tests: one that a machine
  asking while the server is full is told to ask again later; one golden check that agent and
  server read the new messages the same way.
- **A full line answers a random wait of 1 to 30 s** (Ivan, modal, 2026-11-30, simplifying the
  ordered line agreed earlier that day): the server keeps only a count of places in use; a machine
  finding a free place is granted it, and one finding none is told `comeBackWait()`'s random 1 to
  30 s, the sign-in line's draw, and asks again. No arrival order, no kept places, no average
  time: a capped wait would send most of 4,000 machines back together every 30 s, and a random
  wait spreads them (Amazon's "Exponential Backoff And Jitter").
- **A place lapses 60 s after its grant unless its list arrives** (Ivan, modal, 2026-11-30): the
  line keeps each place's grant time; each ask first frees every place granted 60 s or more ago
  whose list never arrived, the catch-up grant's 60 s (`GrantTTL`), so a machine that stalls after
  its grant holds back no other. A list arriving after its place lapsed holds no place and is
  answered `ResendDiscovery`; a place whose list arrived is held through the store, which its own
  30 s limit bounds. Test: a place unused 60 s after its grant goes to the next machine to ask,
  on a clock the test moves.
- **Every "come back later" wait is named `retry_after_secs`** (Ivan, in the session, 2026-11-29:
  "why not make all four use retry_after_secs", and "production has zero active agents at the
  moment"): `DeferDiscovery` carries it, and the three messages carrying `retry_after` today
  (`DeferBackfill`, `ComeBackLater`, `CertificateRefused`) take the same name in commit 3. With no
  agent installed anywhere, nothing reads the old name, so the server never sends both.
- **Each inventory is answered** (Ivan, modal, 2026-11-29): stored, or send again; the agent sends
  again on "send again" and records its fingerprint only on "stored" (today it records it even when
  `try_send` drops the report on a full channel, `edge_sentinel/mod.rs`). Chosen over a 30 s store
  limit. Tests: the agent re-sends on "send again"; the golden check above.
- **The fingerprint is a fixed recipe** (Ivan, modal, 2026-11-30): FNV-1a over the list written
  out byte by byte, each category led by its count, in place of Rust's built-in hash, whose output
  its documentation leaves free to change between releases. Chosen over keeping the built-in hash
  and over adding a hashing library. Test: one fixed list's value is a number written into the
  test, computed by an independent copy of the recipe, so the recipe cannot drift unseen.
- **The agent keeps one fingerprint, on disk** (Ivan, modals, 2026-11-30): the agent's store on
  the machine's disk holds the fingerprint of the last list the server answered `DiscoveryStored`;
  each 30-minute check reads it and sends only a list whose fingerprint differs; `DiscoveryStored`
  writes it and `ResendDiscovery` clears it. No copy in memory. An agent update, reboot or crash
  then sends no list when nothing changed.
- **A server missing a machine's list asks for it at sign-in** (Ivan, modal, 2026-11-30, chosen
  over a weekly resend by the agent): a machine with the capability signing in whose device holds
  no inventory is sent `ResendDiscovery`.
- **Live readings are counted from the machine** (Ivan, modal, 2026-11-29): the harness stamps each
  window with the minute it measured it, keeps the ones it could not send and sends them in order,
  and counts a window on time when `MsgLiveWindowStored` comes back within 5 s of the second it was
  due to leave; the server's own count stays, reported beside it. Test: a window answered 6 s late
  counts as late.
- **The harness paces its inventories as the agent does** (Ivan, modal, 2026-11-29): asks, waits
  its turn, sends, reads the answer; the inventory minutes and the live share read the product as
  it ships. No new test: the nightly already holds both to their limits.
- **How many inventories are stored at once is fixed by one rule over four measured runs** (Ivan,
  modal, 2026-11-29: "testing must show how many lists can be stored at once so the number is
  measured"): the workstation rehearsal runs at 1, 2, 4 and 8 at once, the server rebuilt for each
  run with no new setting. `discoveryStoresAtOnce` takes the value whose run stored the most lists
  a second among the runs keeping 99% or more of live readings within 5 s, counted from the
  machine; a tie takes the smaller value; with no run at 99% it is 1. The catch-up admission
  (`BackfillScheduler`) is not reused: it reads the numeric writer's queue, which inventories
  never touch.
- **The web console takes React Router 8.5.3 and cross-spawn 7.1.2** (Ivan, modal, 2026-12-01), in
  commit 3, whose web audit refused GHSA-2rq8-3rm6-2w8f and GHSA-qhgm-jj2j-75wj (React Router 8.3.0,
  high, fixed from 8.5.1; both reach only pages a server draws, which the console does not) and
  GHSA-ghv9-86vm-4v8m (cross-spawn 7.0.6, critical, fixed from 7.1.0; Windows only, reached only by
  the build tools). React Router moves in `web/package.json` and the lockfile, cross-spawn in the
  lockfile only. No new test: the web and browser tests cover the router, and the audit fails a
  lockfile left on the old lines.
- **An inventory's store has a limit of its own, 30 s** (Ivan, modal, 2026-11-29); alerts keep
  `telemetryPersistTimeout`, 2 s.
- **Commit 2 is hand-run on the ARM runner** (Ivan, modal, 2026-11-29): `perf-shapes.yml` on
  commit 2 reads the log pages and the COPY store on Neoverse-N2; commit 3 carries the turns, the
  answers, the stored fingerprint, the harness's pacing and count, the measured number, the
  administrator technician and the drill's alert; a second ARM hand-run on commit 3 writes the
  promise, in commit 4, which removes this plan.

## Steps, each test first

1. The shared receive budget — landed in c7be3be6 (`receive_budget.go`, wired in `server.go`,
   seven tests in `receive_budget_test.go`; ADR-044, "What the transport holds before a read is
   bounded too").
2. The harness's connection settings — landed in c7be3be6 (`machineDialConfig` in
   `server/tests/loadtest/agent.go`; `agent_test.go` holds it to `client_tls.rs`).
3. The inventory minutes — landed in c7be3be6 (`inventoryWatch` in `inventory_burst.go`,
   `inventory_stored_all_seconds` in the bundle, `inventory_all_seconds` on the row).
4. `burst.yaml` v3 — landed in c7be3be6: a 40-minute inventory phase, `inventory_all_seconds`
   read at 2,400 s and not blocking, the leg's hold 43m.
5. Commit 1 — c7be3be6, on `origin/dev`, CI green.
6. The hand-run on c7be3be6 — `perf-shapes.yml` 46124306720, ARM burst job 140915367802, valid:
   the server stayed up; 4,000 of 4,000 machines connected with no failure; return 64.8 sign-ins a
   second; inventory 3,999 sent, 3,905 stored in 40 minutes (1.6 a second), so
   `inventory_all_seconds` was never reached; live readings 1,544,220 of 2,111,778 stored, 71.6%
   within 5 s (limit 0.99); server 99.1% busy, 84.5% of its memory; log pages 0 of 29 shown.
7. The log pages — landed in ee5c4233: `perf-leg-try.yml` passes `-answer-log-pulls` to the
   harness for the burst walk (beside `-enrol-first -live-every=60s`). Held machines also answer
   a pull in `answerHeldFrame`; the pages stay at 0 until step 14b.
8. Find the slowness — done on the workstation (`~/.cache/opengate/burst-rehearsal/run.sh`, 30 s
   processor profiles back to back, heap profiles every 60 s, 2026-11-28). Over the inventory
   phase's first 19 minutes (37 profiles): `runtime.gcBgMarkWorker` 36.8% and
   `runtime.gcAssistAlloc` 27.4% of the server's processor, `PostgresInventoryRepository.Replace`
   20.8%. The server's heap read 396 MB against Go's 362 MB limit (`go_gc_gomemlimit_bytes`), with
   `go_sched_gomaxprocs_threads` 2. Allocation over the phase: `Replace` 72.7% of every byte,
   `pgtype.encodePlanTextCodecString.Encode` 18.3 GB and `pgproto3.(*Bind).Encode` 10.2 GB, about
   8 MB for each stored 1 MiB inventory. Live heap mid-phase 263 MB: unread stream data
   (`wire.ParseStreamFrame`) 88.6 MB, packet buffers 36 MB, a store in flight 23.9 MB.
9. The store's memory test — landed in ee5c4233: `TestStoringAWholeInventoryTakesAtMostAMebibyte`
   in `server/internal/inventory/postgres_memory_test.go`, serial like
   `telemetry/writer_alloc_test.go` and read the same way (`runtime.MemStats.TotalAlloc` around
   the call, under the race detector the gauntlet runs). It stores one 2,000-package inventory
   whose names and versions are 255 characters, then measures a second store of the same device
   and fails above 1,048,576 bytes. It read 8,260,016 bytes on the array store and 415,760 to
   484,680 on the COPY store over three runs.
10. The store through COPY — landed in ee5c4233: `Replace` takes a connection from its `*sql.DB`,
    reaches pgx's connection through `Raw`, and in one transaction sets the tenant scope with
    `dbtx.SetLocalStatement`, creates the connection's own temporary table if absent
    (`ON COMMIT DELETE ROWS`, its `ord` column a `bigint` holding the row's place as an `int64`),
    loads the report into it through `CopyFrom` from `inventorySource`, which hands pgx each
    component of an accepted kind, sanitized, with its place in the report, merges the last row
    under each key into `device_inventory` (`DISTINCT ON`, ordered by place) with today's
    `ON CONFLICT` update, prunes what the report left out, and commits. `inventoryRowsOf` is gone.
    `TestAWholeInventoryIsWrittenInSevenTrips` counts begin, scope, table, copy, merge, prune and
    commit through the `TraceCopyFromStart` that `testutil.StatementCounter` gained;
    `TestAComponentOfNoAcceptedKindIsSkippedWhereverItStands` holds the skip, and fails when it is
    removed. `postgres_failures_test.go` holds each failed step to stopping the store and naming
    the step, and refuses an ended context and a database on another driver before any write;
    `dbtx/scoped_test.go` holds `Scoped` to the tenant and admin flag it is given (SonarCloud read
    67.4% of the new lines covered without them). `docs/architecture/Database.md` names the store.
11. The rehearsal on the fix — done 2026-11-28, the harness's hold at 43m as the leg's, since a
    hold shorter than the profile ends each machine's stay and its return sends its inventory
    again (a 20m hold sent 6,979 for 4,000 machines). 79 processor profiles: the server used 12.8%
    of a processor over the whole run, `gcBgMarkWorker` 37.8% and `gcAssistAlloc` 17.6% of that,
    `Replace` 0.85%; live heap 236 MB; 3,996 inventories sent and 3,993 stored in the 40-minute
    phase; live readings 1,410,306 of 1,873,824 within 5 s (75.3%), 1,467,258 stored.
11b. Where live readings wait — done 2026-11-28 (`~/.cache/opengate/burst-rehearsal-waits/`:
    `run.sh` with no profilers, the writer's and VictoriaMetrics's counters every 10 s,
    `pg_stat_activity` every 5 s, the cgroup's throttling every 2 s; `analyse.py` reads them). The
    server sat at its 0.25 quota, throttled in every 100 ms period, memory 360-384 MiB, from the
    return to minute 17.5, then fell to 3%. Live readings handed to the writer: 0 a second from
    minute 5 to minute 17 (VictoriaMetrics took 0 rows); at minute 18 the parked minutes arrived at
    10,820 a second, and the run settled 2,576,094 received, 2,074,398 stored, 471,006 `queue_full`,
    30,690 `write_failed`; 2,063,760 within 5 s (80.1%), a share blind to the 12-minute wait before
    the read. The harness sent its missed windows in one second and the 10 s floor refused 24,496
    (`interval_floor`). Postgres held at most 2 sessions active, the rest `ClientRead`. 3,891 of
    4,000 inventories stored; the 109 lost went to `persist_failed` (1,814 writes past the 2 s
    background limit or failed, alerts among them; alerts are answered, inventories are not).
    The workstation's UDP buffers are the 208 KiB default (CI raises them), as in step 11.
12. Commit 2 — ee5c4233, on `origin/dev`, CI 46338604792 green (25 jobs passed, the failure-issue
    job skipped): steps 7, 9 and 10, the HTTPS-only downloads and the agent's `ed25519-dalek` 3.0.0.
    - `--proto '=https'` on the k6 curl in `perf-leg-try.yml`, `load-test.yml` and `soak.yml` and on
      the curl in `scripts/lib/download.sh`; `download.test.sh` and `install-shell-tools.test.sh`
      serve their fake release hosts over HTTPS with a certificate made for the run
      (`CURL_CA_BUNDLE`).
    - `agent/Cargo.toml` takes `ed25519-dalek = "3"` (default features; 3.0 has no `std`
      feature), the lockfile moves curve25519-dalek 4.1.3 → 5.1.0 and drops the sha2 0.10 copy,
      and `agent/deny.toml` loses its `sha2@0.10.9` skip. `update.rs` builds unchanged and its 20
      tests pass; `cargo deny check` and `cargo audit` pass with RUSTSEC-2026-0620 gone.
13. The hand-run on commit 2 — done: `perf-shapes.yml` 46340018236 on ee5c4233, ARM burst job
    141589223819 (try 1, Neoverse-N2), "Read the profile's limits" failed on 6 rows:
    `k6/journeys/log-page` `requests` 0 (limit 30); live `within_5s_share` 0.764 (limit 0.99);
    inventory 3,996 sent and 3,638 stored of 4,000; `aggregate` `error_rate` 0.0005 and no
    `online_all_seconds` number (machines refused at hello, `catch-up-waits-for-sign-ins.md` step
    5); return 62.9 sign-ins a second, register p95 27.2 s; server 99.1% busy, 85.8% of its memory.
    k6 read "a machine is connected to read" 29 of 29 and "log page shown" 0 of 29, each failed
    page answered in well under a second. A throwaway API test (2026-11-30, deleted) showed a
    second signed-up account reading the fleet with 200 and refused the log page with 403 "admin
    access required": the cause step 14b removes. The nightly on ce08ada7 (46503358911, job
    142146985169) read the same rows: 0 pages, live share 0.625, 3,992 sent and 3,693 stored.
14. The agent's inventory turn and answer (protocol, server, agent), test first:
    - Protocol, in Rust and Go: the capability `CapDiscoveryTurns`; `RequestDiscoverySlot` (agent),
      `GrantDiscovery` and `DeferDiscovery` with a `retry_after_secs` (server), and
      `DiscoveryStored` and `ResendDiscovery` (server), each with a golden file both languages read.
    - The rename: `retry_after` becomes `retry_after_secs` in `DeferBackfill`, `ComeBackLater` and
      `CertificateRefused` — `mesh-protocol/src/control.rs`, Go's `protocol/control.go` and
      `control_encode.go`, the agent's `control_loop.rs` and `backfill_loop.rs`, their tests and
      golden files, and the server code that sets the field.
    - Server: a discovery line in `server/internal/agentapi/discovery_line.go`, one per
      `AgentServer`, counts the places in use out of `discoveryStoresAtOnce`, 1 while steps 14-16
      are built and then the value step 17's fixed rule yields. A `RequestDiscoverySlot` finding a
      free place, or from a machine already holding one, is answered `GrantDiscovery`; one finding
      none is answered `DeferDiscovery` with `comeBackWait()`'s random 1 to 30 s. A place is held
      from the grant until the store answers or the machine's connection closes; one whose list
      has not arrived 60 s after its grant (`discoveryPlaceLapse`) is freed at the next ask, and a
      list arriving after that holds no place. A machine with the capability signing in whose
      device holds no inventory (`ListForDevice` with a limit of 1 returns none) is sent
      `ResendDiscovery`. An inventory's store runs under `discoveryPersistTimeout`, 30 s; alerts
      keep `telemetryPersistTimeout`. A stored inventory is answered `DiscoveryStored`; a failed
      one, one past its limit, one refused a store slot, or one from a machine with the capability
      holding no place is answered `ResendDiscovery`. A machine without the capability sends as
      today and is answered nothing.
    - Agent: the fingerprint of the last stored list lives in the agent's store (`edge-tsdb`'s
      `meta` table, beside the confirmed ranges). With the capability, each check reads it, and a
      list whose fingerprint differs sends `RequestDiscoverySlot`, waits for `GrantDiscovery` (on
      `DeferDiscovery` it waits `retry_after_secs` and asks again), and sends the report.
      `DiscoveryStored` writes the fingerprint to the store; `ResendDiscovery` clears it and runs
      the check at once, which then sends the list. A report `try_send` could not queue asks for a
      turn again. One list is in flight at a time: the answer to one starts the next ask.
    - Tests: a machine asking while every place is taken is told to wait 1 to 30 s, and granted
      once a place frees (Go, unit); a place unused 60 s after its grant goes to the next machine
      to ask, the late list holds no place, and a place whose list arrived outlives 60 s (Go, unit,
      on a clock the test moves); a machine with the capability whose list the server lacks is
      sent `ResendDiscovery` at sign-in, which otherwise stays missing unseen (Go); the agent asks
      again on `ResendDiscovery` and records its fingerprint only on `DiscoveryStored` (Rust,
      unit); an agent restarted over a store holding the fingerprint of an unchanged list sends
      nothing, which no other test runs through a restart (Rust); the golden files. The 30 s store
      limit gets no test of its own: a store sharing the 2 s limit again shows as inventories short
      of 4,000 on the burst night, whose `inventory_stored` limit fails it. The rename gets no test
      of its own: the golden files of the three renamed messages, read by both languages, fail on
      a side left on the old name.
    - Done: these tests pass, `make golden` passes, `grep -rnw retry_after` over `agent/crates`
      and `server/` finds nothing, and every Go, Rust and web test passes.
    - Built 2026-11-30: `discovery_line.go` (places held by connection, so a reconnect neither
      inherits nor strands one; `drawSeconds` in `sign_in_line.go` gives the 1 to 30 s draw; each
      place keeps its grant time, `use` marks a place whose list arrived, and `lapse` frees the
      rest at 60 s), `conn_discovery.go` (the interval floor applies only to a connection that
      takes no turns, since a list sent again on `ResendDiscovery` comes within seconds),
      `askForMissingInventory` in `afterSignIn`, `discoveryPersistTimeout` through
      `persistWithin`; the agent's `discovery_turns.rs`, `Stop::nudge` and
      `sleep_blocking_unless` for the check at once, the store's `discovery_fingerprint` in
      `edge-tsdb`, `DiscoveryTurns` advertised with the local store, and an empty list never sent
      with turns. Go `agentapi` (under the race detector) and `protocol`, every agent test,
      clippy, `make golden` and the grep pass.
14b. The burst's log-page technician is an administrator: `load/k6/sign-in.js` signs the
    scenario's technicians up as today and, for `log-pages`, signs in as the fixture's
    administrator (`LOADTEST_ADMIN_EMAIL`, `LOADTEST_ADMIN_PASSWORD`), reads each technician's id
    from `/api/v1/users/me`, adds it to the administrators' group
    (`POST /api/v1/security-groups/00000000-0000-0000-0000-000000000001/members`), and signs it in
    again through `/api/v1/auth/login`, since a session states administrator from the sign-in
    after the change; a `log-pages` sign-in without both values stops with an error naming them.
    `scripts/loadtest-k6-run.sh --sign-in` hands k6 both values when they are set, and
    `perf-leg-try.yml`'s walk step sets them to `perf-admin@opengate-loadtest.invalid` and the
    run's generated password. No new test: the burst's blocking `requests` limit fails a night that
    shows no page. Done: `loadtest-k6-run.test.sh`, `loadtest-k6-alongside.test.sh`,
    `workflow-inputs.test.sh` and `check-comments.test.sh` pass, and step 19's hand-run reads
    `k6/journeys/log-page` `requests` 30 or more. Built 2026-11-30: `promoteToAdministrators` in
    `session.js`; the walk step's `LOADTEST_ADMIN_EMAIL` and `LOADTEST_ADMIN_PASSWORD` take the
    place of `PERF_FIXTURE_PASSWORD`, and the harness's fixture flags read them; the four checks
    pass.
14c. The network drill's alert: the alert step in `.github/workflows/network-drill.yml` takes
    `DRILL_STATUS: ${{ needs.network-drill.result }}` beside `JOB_STATUS`; it sends the
    not-started message whenever `NOT_STARTED` is set, the regression text on a finding, says
    "No alert sent" only when the drill and publish jobs both succeeded with no finding, and
    otherwise sends "did not finish" naming the first status that is not `success`. The alert
    check in `scripts/tests/network-drill.test.sh` runs the step with `JOB_STATUS=success` and
    `DRILL_STATUS=failure`, as the refused night 46475125589 reported, and still asserts the
    refusal's text is sent. Done: that check fails on today's step and passes on the new one, and
    `network-drill.test.sh`, `ci-cd-determinism.test.sh` and `alert-delivery.test.sh` pass. Checked
    2026-11-30: the check failed on the old step and passes on the new one, beside the other two.
15. The harness asks, waits its turn, sends and reads the answer, as the agent does
    (`server/tests/loadtest/inventory_burst.go`), sending again on `ResendDiscovery`. Done: on the
    workstation rehearsal every inventory sent follows a `GrantDiscovery`, and each machine's
    last answer is `DiscoveryStored`. Built 2026-11-30: `inventory_turn.go` (the harness
    advertises `DiscoveryTurns`; a send-again with no call made sends nothing, the harness having
    no list), and the phase prints "Inventory turns: G granted, D deferred, R sent again; S of M
    machines' last answer stored", which the rehearsal reads for this step's done. The places-1
    run read 4,000 granted, 131,347 deferred, 0 sent again, 4,000 of 4,000 last answer stored.
16. The harness counts live windows from the machine: each window carries the minute it measured,
    unsent windows are kept and sent in order, and a window counts on time when its
    `MsgLiveWindowStored` arrives within 5 s of the second it was due to leave; the server's own
    count is reported beside it in the bundle. Test: a window answered 6 s late counts as late.
    Done: the test passes, and the bundle carries both shares. Built 2026-11-30:
    `live_from_machine.go` (a window whose answer was still within its 5 s when the machine left
    is left out), `live_from_machine` in the bundle beside `live_acceptance`, the harness
    advertising `LiveConfirmations` whenever it sends live windows, and the
    `catchup/live/drain` row's `within_5s_share` read from the machines; the row carries no server
    share, since every row a leg writes needs a limit and the bundle already holds it.
17. The measured number, by a fixed rule that leaves nothing to pick: the workstation burst
    rehearsal at production's limits with steps 14-16, the server rebuilt with
    `discoveryStoresAtOnce` at 1, 2, 4 and 8. The constant takes the value whose run stored the
    most lists a second among the runs keeping 99% or more of live readings within 5 s, counted
    from the machine; a tie takes the smaller value, and with no run at 99% it takes 1, the run
    interfering least with live readings. A run's lists a second is its `inventory_stored` over
    the seconds from the inventory phase's start until every list was stored
    (`inventory_stored_all_seconds`), or over the phase's 2,400 s where not every list was. Each
    run is `~/.cache/opengate/burst-rehearsal-turns/run.sh places-N`, its bundle and harness log
    under `runs/places-N`, the machine kept otherwise idle while it runs. Done: the constant holds
    that value in `discovery_line.go`, and each run's lists a second and live share are written
    into ADR-044.
    - Run 2026-11-30, each storing 4,000 of 4,000 lists with 0 sent again and every machine's
      last answer `DiscoveryStored`; places-1 ran before the 60 s lapse, which a harness sending
      at once on its grant never reaches:
      - places-1: last list at 1,200.0 s, 3.33 a second; live 161,179 of 161,798 on time, 99.62%.
      - places-2: 810.0 s, 4.94 a second; live 161,590 of 162,165, 99.65%.
      - places-4: 765.0 s, 5.23 a second; live 161,595 of 162,196, 99.63%.
      - places-8: 805.0 s, 4.97 a second; live 161,543 of 162,161, 99.62%.
    - Every run kept 99% or more, so the rule takes places-4: `discoveryStoresAtOnce` is 4, and
      ADR-044's "How many lists are stored at once is measured" holds the four runs.
    - Each run's verdict failed only on retained goroutines, 1.34 to 1.74 an operation, as step
      11b's run before the turns read 1.66; the rule reads only the lists a second and the live
      share.
18. Docs: ADR-044 (inventory turns and answers, the random 1 to 30 s wait, the 60 s lapse of an
    unused place, the 30 s store limit, the live count from the machine, the measured number);
    `docs/architecture/Wire-Protocol.md` (the five new messages, the capability, the lapse, and
    `retry_after_secs` in the three renamed messages); `docs/product/Fleet-and-Devices.md`'s
    Inventory section (after a fleet-wide change the server takes changed inventories in turn, so
    a machine's list can arrive minutes later, and a restart with nothing changed sends none);
    `docs/infrastructure/Non-Functional-Testing.md`'s burst leg (the inventories sent in turns,
    and the log pages opened by an administrator technician); ADR-052 (the store keeps the
    fingerprint of the last stored list). Done: the doc gates in the gauntlet pass. Written
    2026-11-30, ADR-044's measured runs included; `docs-live-state`, `docs-seam` and
    `check-doc-links` pass.
19. The promise, by a fixed rule that leaves nothing to pick: a hand-run of `perf-shapes.yml` on
    commit 3, its ARM burst leg read by job and step; `burst.yaml`'s `inventory_all_seconds` limit
    becomes that run's `inventory_stored_all_seconds` rounded up to the next whole minute,
    blocking; `burst_profile_test.go` holds it; ADR-044 names the store, the turns, the promise and
    the run that measured it. Done: that run reads `k6/journeys/log-page` `requests` 30 or more,
    the commit landing the promise is on `origin/dev`, and this plan is deleted in it with its
    `phases.md` row.

## Commits

1. c7be3be6 — steps 1-4, with the commit-check work and the two retired plans removed.
2. ee5c4233 — steps 7, 9, 10 and 12: the log pages, the store's memory test, the COPY store, the
   HTTPS-only downloads and the agent's `ed25519-dalek` 3.0.0.
3. Steps 14, 14b, 14c and 15-18, after step 13's hand-run on commit 2, with React Router 8.5.3
   and cross-spawn 7.1.2 for the web audit.
4. Step 19, removing this plan.

## Done when

- The ARM burst leg stores all 4,000 inventories, keeps the live readings within their limit as the
  machine counts them, shows 30 or more log pages, and its minutes are the blocking limit in
  `burst.yaml`.
- A night the network drill does not start or finish sends its alert.
- An agent restarted with an unchanged list sends no list.
- This plan is deleted in the commit landing step 19, with its `phases.md` row.
