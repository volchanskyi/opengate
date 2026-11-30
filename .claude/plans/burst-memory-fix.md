# The burst's memory fix, and the minutes its inventories take

Status: active. Every point is settled with Ivan (modals, 2026-11-27 to 2026-11-29); commit 2 is next, then its hand-run on the ARM runner.

Split out of `catch-up-waits-for-sign-ins.md` as its step 1 (Ivan, modal, 2026-11-27), so a commit
can name an active plan while that plan's later steps wait on readings.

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
  3,808 of 4,000 inventories stored.

## Decided (Ivan, modals, 2026-11-27 to 2026-11-29)

- **Fix: a shared budget.** Each machine connection opens with a 16 KiB window (stream and
  connection) and grows, to at most 1 MiB, only by drawing on one budget for the whole server, 5% of
  Go's memory limit like the read allowance, handed back when the connection closes.
- **The inventory promise is the pace measured, written down** (Ivan, modal, 2026-11-27): all
  4,000 stored within the seconds the ARM burst leg on the fix's commit measures, rounded up to the
  whole minute, blocking.
- **The minutes are a measurement of the harness**, read the way it reads the last machine coming
  online: the harness asks the server for its stored count every 5 s through the inventory phase
  and keeps the seconds from the phase's start until that count first reaches the phase's machines.
- **The harness waits as the agent does:** a 90 s idle limit and a check-in every 30 s, the agent's
  own (`IDLE_TIMEOUT_SECS`, `KEEP_ALIVE_SECS` in `agent/crates/mesh-agent/src/client_tls.rs`).
- **The burst's log pages are answered:** its machines start with `-answer-log-pulls`, in this
  plan's next commit (Ivan, modal, 2026-11-28). The existing `k6/journeys/log-page` `requests`
  limit already fails a night that shows no page, so no new test is added.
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
  saying so; the server lets a few machines send at a time, at the pace it stores them, and tells
  the rest to ask again later, as catch-up turns already do. Machines without the new capability
  send as today. Chosen over a random start on the machine (Tactical RMM's way) and over a second
  stream or paged inventories. Tests: one that a machine asking while the server is full is told to
  ask again later; one golden check that agent and server read the new messages the same way.
- **Each inventory is answered** (Ivan, modal, 2026-11-29): stored, or send again; the agent sends
  again on "send again" and records its fingerprint only on "stored" (today it records it even when
  `try_send` drops the report on a full channel, `edge_sentinel/mod.rs`). Chosen over a 30 s store
  limit. Tests: the agent re-sends on "send again"; the golden check above.
- **Live readings are counted from the machine** (Ivan, modal, 2026-11-29): the harness stamps each
  window with the minute it measured it, keeps the ones it could not send and sends them in order,
  and counts a window on time when `MsgLiveWindowStored` comes back within 5 s of the second it was
  due to leave; the server's own count stays, reported beside it. Test: a window answered 6 s late
  counts as late.
- **The harness paces its inventories as the agent does** (Ivan, modal, 2026-11-29): asks, waits
  its turn, sends, reads the answer; the inventory minutes and the live share read the product as
  it ships. No new test: the nightly already holds both to their limits.
- **How many inventories are stored at once is a fixed number, measured** (Ivan, modal,
  2026-11-29: "testing must show how many lists can be stored at once so the number is
  measured"): the workstation rehearsal runs at 1, 2, 4 and 8 at once, the server rebuilt for each
  run with no new setting, and the number is the one storing the most lists a second among those
  keeping live readings at 99% or more within 5 s, counted from the machine. Waiting machines are
  served in arrival order, each told to ask again after its place in the line times the measured
  time to store one list. The catch-up admission (`BackfillScheduler`) is not reused: it reads the
  numeric writer's queue, which inventories never touch.
- **An inventory's store has a limit of its own, 30 s** (Ivan, modal, 2026-11-29); alerts keep
  `telemetryPersistTimeout`, 2 s.
- **Commit 2 is hand-run on the ARM runner** (Ivan, modal, 2026-11-29): `perf-shapes.yml` on
  commit 2 reads the log pages and the COPY store on Neoverse-N2; commit 3 carries the turns, the
  answers, the harness's pacing and count, and the measured number; a second ARM hand-run on
  commit 3 writes the promise, in commit 4, which removes this plan.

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
7. The log pages — built: `perf-leg-try.yml` passes `-answer-log-pulls` to the harness for the
   burst walk (beside `-enrol-first -live-every=60s`). Done: the next burst run reads
   `k6/journeys/log-page` `requests` at 30 or more.
8. Find the slowness — done on the workstation (`~/.cache/opengate/burst-rehearsal/run.sh`, 30 s
   processor profiles back to back, heap profiles every 60 s, 2026-11-28). Over the inventory
   phase's first 19 minutes (37 profiles): `runtime.gcBgMarkWorker` 36.8% and
   `runtime.gcAssistAlloc` 27.4% of the server's processor, `PostgresInventoryRepository.Replace`
   20.8%. The server's heap read 396 MB against Go's 362 MB limit (`go_gc_gomemlimit_bytes`), with
   `go_sched_gomaxprocs_threads` 2. Allocation over the phase: `Replace` 72.7% of every byte,
   `pgtype.encodePlanTextCodecString.Encode` 18.3 GB and `pgproto3.(*Bind).Encode` 10.2 GB, about
   8 MB for each stored 1 MiB inventory. Live heap mid-phase 263 MB: unread stream data
   (`wire.ParseStreamFrame`) 88.6 MB, packet buffers 36 MB, a store in flight 23.9 MB.
9. The store's memory test — built: `TestStoringAWholeInventoryTakesAtMostAMebibyte` in
   `server/internal/inventory/postgres_memory_test.go`, serial like
   `telemetry/writer_alloc_test.go` and read the same way (`runtime.MemStats.TotalAlloc` around
   the call, under the race detector the gauntlet runs). It stores one 2,000-package inventory
   whose names and versions are 255 characters, then measures a second store of the same device
   and fails above 1,048,576 bytes. It read 8,260,016 bytes on the array store and 415,760 to
   484,680 on the COPY store over three runs.
10. The store through COPY — built: `Replace` takes a connection from its `*sql.DB`, reaches pgx's
    connection through `Raw`, and in one transaction sets the tenant scope with
    `dbtx.SetLocalStatement`, creates the connection's own temporary table if absent
    (`ON COMMIT DELETE ROWS`, its `ord` column a `bigint` holding the row's place as an `int64`),
    loads the report into it through `CopyFrom` from `inventorySource`, which hands pgx each
    component of an accepted kind, sanitized, with its place in the report, merges the last row
    under each key into `device_inventory` (`DISTINCT ON`, ordered by place) with today's
    `ON CONFLICT` update, prunes what the report left out, and commits. `inventoryRowsOf` is gone.
    `TestAWholeInventoryIsWrittenInSevenTrips` counts begin, scope, table, copy, merge, prune and
    commit through the `TraceCopyFromStart` that `testutil.StatementCounter` gained;
    `TestAComponentOfNoAcceptedKindIsSkippedWhereverItStands` holds the skip, and fails when it is
    removed. `docs/architecture/Database.md` names the store. Every test under `server/internal/`
    passes under the race detector, and `make taint-go` reports 0 issues.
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
12. Commit 2 — steps 7, 9 and 10, the HTTPS-only downloads and the agent's `ed25519-dalek` 3.0.0:
    - `--proto '=https'` on the k6 curl in `perf-leg-try.yml`, `load-test.yml` and `soak.yml` and on
      the curl in `scripts/lib/download.sh`; `download.test.sh` and `install-shell-tools.test.sh`
      serve their fake release hosts over HTTPS with a certificate made for the run
      (`CURL_CA_BUNDLE`).
    - `agent/Cargo.toml` takes `ed25519-dalek = "3"` (default features; 3.0 has no `std`
      feature), the lockfile moves curve25519-dalek 4.1.3 → 5.1.0 and drops the sha2 0.10 copy,
      and `agent/deny.toml` loses its `sha2@0.10.9` skip. `update.rs` builds unchanged and its 20
      tests pass.
    - Done: `cargo deny check` and `cargo audit` pass with RUSTSEC-2026-0620 gone; the commit names
      this plan and is on `origin/dev` with CI green.
13. The hand-run on commit 2 — `perf-shapes.yml` by hand on commit 2, its ARM burst job read by
    job and step. Done: the run's log-page `requests`, inventories sent and stored, live share and
    the server's processor and memory are written into this step, and the log pages read 30 or
    more.
14. The agent's inventory turn and answer (protocol, server, agent), test first:
    - Protocol, in Rust and Go: the capability `CapDiscoveryTurns`; `RequestDiscoverySlot` (agent),
      `GrantDiscovery` and `DeferDiscovery` with a `retry_after_secs` (server), and
      `DiscoveryStored` and `ResendDiscovery` (server), each with a golden file both languages read.
    - Server: a discovery line in `server/internal/agentapi/discovery_line.go` stores
      `discoveryStoresAtOnce` inventories at once, its value the one step 17 measures; a request
      with a free place is granted, the rest wait in arrival order, each deferred by its place
      times the mean time of the lists stored so far, 30 s each until one is stored. An
      inventory's store runs under `discoveryPersistTimeout`, 30 s; alerts keep
      `telemetryPersistTimeout`. A stored inventory is answered `DiscoveryStored`; a failed one,
      one past its limit or one refused a store slot is answered `ResendDiscovery`. A machine
      without the capability sends as today and is answered nothing.
    - Agent: with the capability, a new fingerprint sends `RequestDiscoverySlot`, waits for
      `GrantDiscovery` (on `DeferDiscovery` it waits `retry_after_secs` and asks again), sends the
      report, and records the fingerprint only on `DiscoveryStored`; on `ResendDiscovery`, or a
      report `try_send` could not queue, it asks for a turn again.
    - Tests: a machine asking while every place is taken is deferred, and granted once a place
      frees (Go, unit, fake clock); the agent asks again on `ResendDiscovery` and records its
      fingerprint only on `DiscoveryStored` (Rust, unit); the golden files. The 30 s limit gets no
      test of its own: a store sharing the 2 s limit again shows as inventories short of 4,000 on
      the burst night, whose `inventory_stored` limit fails it.
    - Done: these tests pass, `make golden` passes, and every Go, Rust and web test passes.
15. The harness asks, waits its turn, sends and reads the answer, as the agent does
    (`server/tests/loadtest/inventory_burst.go`), sending again on `ResendDiscovery`. Done: on the
    workstation rehearsal every inventory sent follows a `GrantDiscovery`, and each machine's
    last answer is `DiscoveryStored`.
16. The harness counts live windows from the machine: each window carries the minute it measured,
    unsent windows are kept and sent in order, and a window counts on time when its
    `MsgLiveWindowStored` arrives within 5 s of the second it was due to leave; the server's own
    count is reported beside it in the bundle. Test: a window answered 6 s late counts as late.
    Done: the test passes, and the bundle carries both shares.
17. The measured number: the workstation burst rehearsal at production's limits with steps 14-16,
    the server rebuilt with `discoveryStoresAtOnce` at 1, 2, 4 and 8. The constant takes the value
    whose run stored the most lists a second among the runs keeping 99% or more of live readings
    within 5 s, counted from the machine; a tie takes the smaller value, and with no run at 99% it
    takes 1, the run interfering least with live readings. Done: the constant holds that value in
    `discovery_line.go`, and each run's lists a second and live share are written into ADR-044.
18. Docs: ADR-044 (inventory turns and answers, the 30 s store limit, the live count from the
    machine, the measured number); `docs/architecture/Wire-Protocol.md` (the five new messages
    and the capability); `docs/product/Fleet-and-Devices.md`'s Inventory section (after a
    fleet-wide change the server takes changed inventories in turn, so a machine's list can arrive
    minutes later). ADR-052 is untouched: the fingerprint stays in the agent's memory. Done: the
    doc gates in the gauntlet pass.
19. The promise: a hand-run of `perf-shapes.yml` on commit 3, its ARM burst leg read by job and
    step; `burst.yaml`'s `inventory_all_seconds` limit becomes that run's seconds rounded up to the
    whole minute, blocking; `burst_profile_test.go` holds it; ADR-044 names the store, the turns,
    the promise and the run that measured it. Done: the commit landing it is on `origin/dev`, and
    this plan is deleted in it with its `phases.md` row.

## Commits

1. c7be3be6 — steps 1-4, with the commit-check work and the two retired plans removed.
2. Steps 7, 9, 10 and 12: the log pages, the store's memory test, the COPY store, the HTTPS-only
   downloads and the agent's `ed25519-dalek` 3.0.0.
3. Steps 14-18, after step 13's hand-run on commit 2.
4. Step 19, removing this plan.

## Done when

- The ARM burst leg stores all 4,000 inventories, keeps the live readings within their limit as the
  machine counts them, and its minutes are the blocking limit in `burst.yaml`.
- This plan is deleted in the commit landing step 19, with its `phases.md` row.
