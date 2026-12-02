# The burst's memory fix, and the minutes its inventories take

Status: active. Every point is settled with Ivan (modals and messages, 2026-11-27 to 2026-12-01); commits 1 to 3 landed (c7be3be6, ee5c4233, 63cd4586), commit 3b carries steps 18b to 18h and the diagram checker's ws 8.23.1, step 18i's rehearsal finds why machines are turned away at hello and commit 3c fixes it, and step 19's ARM run writes the promise in commit 4.

Split out of `catch-up-waits-for-sign-ins.md` as its step 1 (Ivan, modal, 2026-11-27), so a commit
can name an active plan while that plan's later steps wait on readings. That plan's step 5, the
machines refused at hello, moved here as steps 18i and 18j (Ivan, modal, 2026-12-01).

Two numbers in this plan come from runs, each by a fixed rule stated in full where it is used, so
neither is a choice left to the work: `discoveryStoresAtOnce` (step 17's rule over its four
workstation runs) and `burst.yaml`'s `inventory_all_seconds` limit (step 19's rule over the ARM
hand-run on commit 3c).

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
- The ARM hand-run on commit 3 (`perf-shapes.yml` 46622923092, burst job 142557091756, try 1,
  2026-12-01) stored inventories in turns as built (3,997 granted, 120,253 deferred, 0 sent again,
  3,997 of 4,000 last answers `DiscoveryStored`), and failed 6 blocking rows:
  - log pages 0 of 29 shown: the harness never advertises `DeviceLogs` (`agentCapabilities` in
    `server/tests/loadtest/agent.go`), so the server answers every pull "logs not available";
    the administrator technician of step 14b had removed the 403 that hid it;
  - 3 machines refused at hello (`CONNECTION_REFUSED`), so 3,997 inventories, no
    `online_all_seconds`, no `inventory_stored_all_seconds`, an `aggregate` `error_rate` of
    0.00075; the ARM runs read 0, 0, 2, 2, 0 and 3 refused (46124306720 to 46622923092);
  - live readings 160,494 of 162,606 on time as the machines counted them, 98.70% (the server's
    count 100%; the workstation runs 99.62% to 99.65%).
- The same run's spike leg (job 142557091691) failed only on the live row: commit 3 read the
  `catchup/live/drain` row's share from the machines alone, and only the catch-up and burst walks
  count from the machines, so the eight other legs holding that row (peak, spike, breakpoint,
  scaling, volume-500, -2000 and -8000, soak) read 0 against their 0.99.
- Commit 3's CI run 46622818617 failed only on Config Lint's "Install gitleaks": GitHub's download
  host answered an error curl's `--retry` does not retry, so commit 3 never reached `main`. Five
  downloads in `ci.yml` (gitleaks, hadolint, helm, kubeconform, conftest) call curl themselves
  rather than `scripts/lib/download.sh`, which retries every error.
- Why machines are turned away at hello (from `catch-up-waits-for-sign-ins.md`): quic-go finishes
  the handshake, then refuses the connection when its 32 places for finished connections waiting
  on the server's `Accept` are full (`handleNewConn`, `protocol.MaxAcceptQueueSize`). The machine
  listener's loop (`listener.Accept` in `server.go`) takes one connection at a time, starts its
  budget watch and hands it to a goroutine of its own; the server sets no `GetConfigForClient` or
  `ConnContext`, so a full accept queue is quic-go's only refusal. The ARM catch-up nights of
  2026-11-28 and 2026-11-29 lost 2 machines each the same way. The workstation runs of step 17
  refused none, their register p95 28 s against the ARM run's 53.8 s.

## Decided (Ivan, modals and messages, 2026-11-27 to 2026-12-01)

- **Fix: a shared budget.** Each machine connection opens with a 16 KiB window (stream and
  connection) and grows, to at most 1 MiB, only by drawing on one budget for the whole server, 5% of
  Go's memory limit like the read allowance, handed back when the connection closes.
- **The inventory promise is the pace measured, written down by one rule** (Ivan, modal,
  2026-11-27): `burst.yaml`'s `inventory_all_seconds` limit is the `inventory_stored_all_seconds`
  the ARM burst leg reads on the hand-run of step 19, rounded up to the next whole minute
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
  `network-drill.test.sh` is fed the publish job's real `success`, so it fails on the old step; no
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
  Machines without the new capability send as before. Chosen over a random start on the machine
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
  moment"): `DeferDiscovery` carries it, and the three messages carrying `retry_after` before
  commit 3 (`DeferBackfill`, `ComeBackLater`, `CertificateRefused`) take the same name. With no
  agent installed anywhere, nothing reads the old name, so the server never sends both.
- **Each inventory is answered** (Ivan, modal, 2026-11-29): stored, or send again; the agent sends
  again on "send again" and records its fingerprint only on "stored". Chosen over a 30 s store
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
  the build tools). No new test: the web and browser tests cover the router, and the audit fails a
  lockfile left on the old lines.
- **An inventory's store has a limit of its own, 30 s** (Ivan, modal, 2026-11-29); alerts keep
  `telemetryPersistTimeout`, 2 s.
- **Commit 2 is hand-run on the ARM runner** (Ivan, modal, 2026-11-29): `perf-shapes.yml` on
  commit 2 reads the log pages and the COPY store on Neoverse-N2; commit 3 carries the turns, the
  answers, the stored fingerprint, the harness's pacing and count, the measured number, the
  administrator technician and the drill's alert; the ARM hand-run of step 19 writes the promise,
  in commit 4, which removes this plan.
- **The live row reads the machines' count where the bundle carries it, else the server's**
  (Ivan, modal, 2026-12-01): only the catch-up and burst walks count from the machines, so every
  other leg holding the row reads the server's `live_acceptance` share as before commit 3. Test:
  a bundle holding only the server's count reads the server's share.
- **The harness advertises `DeviceLogs` when it answers log pulls** (Ivan, modal, 2026-12-01):
  `agentCapabilities` adds it under `answerLogPulls`, as an agent that reads its machine's logs
  does. No new test: the burst's blocking `requests` limit fails a night that shows no page.
- **CI's downloads go through the shared helper** (Ivan, modal, 2026-12-01): the five curl
  downloads in `ci.yml` call `download` from `scripts/lib/download.sh` (every error retried, HTTPS
  only). No new test: a download that fails still fails its step, and `download.test.sh` holds
  the helper.
- **A speed job's tries live in the workflow that calls them** (Ivan, modal, 2026-12-01):
  `perf-leg-try.yml` folds into `perf-leg.yml` and `e2e-performance-try.yml` into
  `e2e-performance.yml`; the try's steps are written once under `try-1` (`steps: &try-steps`) and
  named by `try-2` to `try-4` (`steps: *try-steps`), since GitHub reads anchors but no merge
  keys; actionlint 1.7.12 reads them (probed 2026-12-01). The rule's "A speed job measures on a
  permitted processor" and its `permitted-processor` check read tries as jobs `try-1` to `try-4`.
  No new test.
- **The fault drill runs in `cd.yml`** (Ivan, modal, 2026-12-01): `fault-tolerance.yml`, which only
  `cd.yml` calls, becomes its `staging-fault-drills` job, its concurrency group on the job;
  `fault-ci.test.sh` and `workflow-identity.test.sh` read `cd.yml`. No new test.
- **A shared workflow says so** (Ivan, modal, 2026-12-01): every workflow other workflows call is
  named "Shared … WF" ("Shared Perf Leg WF", "Shared Perf Trend WF"), with a short header comment
  saying what it does and which workflows call it. No new workflow file or job beyond what a step
  names (Ivan: stop creating extra workflow files and jobs).
- **The machines' live count is kept by phase** (Ivan, modal, 2026-12-01): each window counts in
  the phase during which it was due to leave, and the bundle and the harness's summary carry each
  phase's count beside the total; the limits read only the total. Test: a window due in the
  return and answered after the inventory phase began counts in the return.
- **The machines turned away at hello are found and fixed here, before step 19's run** (Ivan,
  modal, 2026-12-01, moving `catch-up-waits-for-sign-ins.md` step 5): the harness keeps its single
  redial, so a refusal stays visible on the night, and the server takes in every connection whose
  handshake it finished (Ivan, modal, 2026-11-29, chosen over the harness redialling as the agent
  does). Holding the burst at 3,800 machines was set aside: the refusals are random, and 4,000 is
  ADR-131's promise for one server.
- **The diagram checker takes ws 8.23.1** (Ivan, modal, 2026-12-01), in commit 3b: commit 3b's
  `npm audit (mermaid-validate)` refused GHSA-37g9-w4hg-h9qr (ws 8.21.0, high: a peer flooding
  pings while refusing to read the replies exhausts memory), published 2026-12-01 and fixed only
  from 8.23.0. ws reaches `tools/mermaid-validate` only through jsdom, which accepts 8.23, so the
  checker's lockfile alone moves; the diagram check read 0.71 s before and 0.68 s after. Chosen
  over a dated exception. No new test: the audit fails a lockfile left on 8.21.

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
   a pull in `answerHeldFrame`.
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
    under each key into `device_inventory` (`DISTINCT ON`, ordered by place) with the
    `ON CONFLICT` update, prunes what the report left out, and commits.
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
    background limit or failed, alerts among them; alerts were answered, inventories were not).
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
    `online_all_seconds` number (machines refused at hello, steps 18i and 18j); return 62.9
    sign-ins a second, register p95 27.2 s; server 99.1% busy, 85.8% of its memory. k6 read "a
    machine is connected to read" 29 of 29 and "log page shown" 0 of 29, each failed page answered
    in well under a second. A throwaway API test (2026-11-30, deleted) showed a second signed-up
    account reading the fleet with 200 and refused the log page with 403 "admin access required":
    the cause step 14b removes. The nightly on ce08ada7 (46503358911, job 142146985169) read the
    same rows: 0 pages, live share 0.625, 3,992 sent and 3,693 stored.
14. The agent's inventory turn and answer (protocol, server, agent) — landed in 63cd4586:
    - Protocol, in Rust and Go: the capability `CapDiscoveryTurns`; `RequestDiscoverySlot` (agent),
      `GrantDiscovery` and `DeferDiscovery` with a `retry_after_secs` (server), and
      `DiscoveryStored` and `ResendDiscovery` (server), each with a golden file both languages read.
    - The rename: `retry_after` became `retry_after_secs` in `DeferBackfill`, `ComeBackLater` and
      `CertificateRefused`, in both languages, their tests and golden files.
    - Server: `discovery_line.go`, one line per `AgentServer`, counts the places in use out of
      `discoveryStoresAtOnce`; places are held by connection, so a reconnect neither inherits nor
      strands one; each place keeps its grant time, `use` marks one whose list arrived, and `lapse`
      frees the rest at 60 s; `drawSeconds` in `sign_in_line.go` gives the 1 to 30 s draw.
      `conn_discovery.go` answers `GrantDiscovery`, `DeferDiscovery`, `DiscoveryStored` and
      `ResendDiscovery`; the interval floor applies only to a connection that takes no turns.
      `askForMissingInventory` in `afterSignIn` sends `ResendDiscovery` to a machine with the
      capability whose device holds no inventory. An inventory's store runs under
      `discoveryPersistTimeout`, 30 s, through `persistWithin`.
    - Agent: `discovery_turns.rs`, `Stop::nudge` and `sleep_blocking_unless` for the check at once,
      the store's `discovery_fingerprint` in `edge-tsdb`'s `meta` table, `DiscoveryTurns`
      advertised with the local store, an empty list never sent with turns, and one list in flight
      at a time.
    - Tests: the line's grant, wait and lapse (Go, unit, on a clock the test moves); the sign-in
      ask for a missing list (Go); the agent's resend and fingerprint-on-stored (Rust, unit); an
      agent restarted over a stored fingerprint of an unchanged list sends nothing (Rust); the
      golden files.
14b. The burst's log-page technician is an administrator — landed in 63cd4586:
    `promoteToAdministrators` in `load/k6/session.js` signs in as the fixture's administrator
    (`LOADTEST_ADMIN_EMAIL`, `LOADTEST_ADMIN_PASSWORD`), adds each `log-pages` technician to the
    administrators' group and signs it in again; `scripts/loadtest-k6-run.sh --sign-in` hands k6
    both values, and `perf-leg-try.yml`'s walk step sets them.
14c. The network drill's alert — landed in 63cd4586: the alert step in
    `.github/workflows/network-drill.yml` reads `DRILL_STATUS` beside `JOB_STATUS` and sends the
    not-started message whenever `NOT_STARTED` is set; `network-drill.test.sh` feeds it
    `JOB_STATUS=success` and `DRILL_STATUS=failure`, as the refused night 46475125589 reported.
15. The harness takes inventory turns as the agent does — landed in 63cd4586:
    `inventory_turn.go`; the phase prints "Inventory turns: G granted, D deferred, R sent again;
    S of M machines' last answer stored".
16. The harness counts live windows from the machine — landed in 63cd4586:
    `live_from_machine.go` (a window whose answer was still within its 5 s when the machine left
    is left out), `live_from_machine` in the bundle beside `live_acceptance`, the harness
    advertising `LiveConfirmations` whenever it sends live windows. The `catchup/live/drain` row
    reads the machines' share where the bundle carries it and the server's where it does not
    (step 18b).
17. The measured number — done 2026-11-30 by the fixed rule: the workstation burst rehearsal at
    production's limits with steps 14-16, the server rebuilt with `discoveryStoresAtOnce` at 1, 2,
    4 and 8; the constant takes the value whose run stored the most lists a second among the runs
    keeping 99% or more of live readings within 5 s, counted from the machine; a tie takes the
    smaller value, and with no run at 99% it takes 1. A run's lists a second is its
    `inventory_stored` over its `inventory_stored_all_seconds`, or over the phase's 2,400 s where
    not every list was stored. Each run is `~/.cache/opengate/burst-rehearsal-turns/run.sh
    places-N`, each storing 4,000 of 4,000 lists with 0 sent again and every machine's last answer
    `DiscoveryStored`:
    - places-1: last list at 1,200.0 s, 3.33 a second; live 161,179 of 161,798 on time, 99.62%.
    - places-2: 810.0 s, 4.94 a second; live 161,590 of 162,165, 99.65%.
    - places-4: 765.0 s, 5.23 a second; live 161,595 of 162,196, 99.63%.
    - places-8: 805.0 s, 4.97 a second; live 161,543 of 162,161, 99.62%.
    - Every run kept 99% or more, so the rule took places-4: `discoveryStoresAtOnce` is 4, and
      ADR-044's "How many lists are stored at once is measured" holds the four runs. Each run's
      verdict failed only on retained goroutines, 1.34 to 1.74 an operation, as step 11b's run
      before the turns read 1.66; the rule reads only the lists a second and the live share.
18. Docs — landed in 63cd4586: ADR-044, ADR-052, `docs/architecture/Wire-Protocol.md`,
    `docs/product/Fleet-and-Devices.md`'s Inventory section and
    `docs/infrastructure/Non-Functional-Testing.md`'s burst leg.
18a. Commit 3 — 63cd4586, on `origin/dev`: steps 14 to 18, React Router 8.5.3 and cross-spawn
    7.1.2. Its CI run 46622818617 failed only on "Install gitleaks" (step 18d), so it reaches
    `main` with commit 3b. The ARM hand-run on it (46622923092) is read in Why.
18b. The live row — built on dev, uncommitted: `scripts/loadtest-bundle-rows.sh` reads the
    `catchup/live/drain` row's `within_5s_share` from `.live_from_machine` when the bundle carries
    it, else `.live_acceptance.within_five_seconds` over `.live_acceptance.received`; a new case in
    `scripts/tests/loadtest-bundle-rows.test.sh` deletes `live_from_machine` from the full bundle
    and reads the server's 0.992; one sentence in `Non-Functional-Testing.md`'s burst leg says so.
    Done: `loadtest-bundle-rows.test.sh` passes (63 of 63), and the new case fails on commit 3's
    script.
18c. The harness advertises `DeviceLogs`: `agentCapabilities` in
    `server/tests/loadtest/agent.go` appends `protocol.CapDeviceLogs` when `opts.answerLogPulls`,
    its comment naming it. Done: the loadtest package's tests pass, and step 19's run reads
    `k6/journeys/log-page` `requests` 30 or more.
18d. CI's downloads: `ci.yml`'s "Install gitleaks", "Install hadolint" and "Install helm,
    kubeconform, conftest" source `scripts/lib/download.sh` and call `download <url> <file>` for
    each of the five, with no curl of their own; the versions stay where they are. Done:
    `grep -n curl .github/workflows/ci.yml` finds none in those three steps, actionlint and
    `tool-version-parity.test.sh` pass, and commit 3b's CI run passes Config Lint.
18e. The tries fold into their callers:
    - `perf-leg.yml`: jobs `try-1` to `try-4` run the try themselves (`runs-on`,
      `timeout-minutes`, `outputs` and `env` from `perf-leg-try.yml`'s `leg` job, each written once
      under `try-1` with an anchor and named by alias in the others; `steps: &try-steps` under
      `try-1`, `steps: *try-steps` under the others), `try-2` to `try-4` keep their `needs` and
      `if`, the `skipped` job is unchanged, and `perf-leg-try.yml` is deleted. Each try's name
      states its leg and its try (`${{ inputs.title }} (try N)`).
    - `e2e-performance.yml` the same over `e2e-performance-try.yml`'s `e2e` job, each try named
      `E2E speed specs (Chromium, try N)`, and `e2e-performance-try.yml` is deleted; the alert job
      is unchanged.
    - The rule `.claude/rules/ci-cd-determinism.md` "A speed job measures on a permitted
      processor" says the job runs as jobs `try-1` to `try-4` of the workflow that calls them;
      `permitted-processor` in `scripts/tests/ci-cd-determinism.test.sh` reads every workflow
      holding a `try-1` job, and its demo workflows take that shape.
    - The tests that read a try file read its caller: `perf-stack.test.sh`,
      `loadtest-generator-share.test.sh`, `e2e-speed-nightly.test.sh` and
      `e2e-stack-machines.test.sh`, each try held to `try-1`'s job; the comment in
      `docker-hub-mirror.test.sh` follows.
    - Docs naming a try file name its caller: ADR-107, `CI-Pipeline.md`, `Testing.md`,
      `Non-Functional-Testing.md`, and `.claude/skills/nightly-review/SKILL.md`'s step 1.
    - Done: both try files are gone, `git grep -e perf-leg-try -e e2e-performance-try` finds
      nothing outside this plan, actionlint passes, and every shell test passes.
18f. The fault drill in `cd.yml`: `staging-fault-drills` becomes a job of its own with
    `fault-tolerance.yml`'s `drill` job's `runs-on`, `environment`, `timeout-minutes`, `outputs`,
    `env` and steps, the scenario read from `vars.STAGING_FAULT_PROFILE || 'pod-delete'` and the
    build under test from `needs.resolve-tag.outputs.image_tag` through the job's `env`, its
    secrets named directly, and `concurrency: fault-tolerance-staging` on the job; its `needs` and
    `if` are unchanged. `fault-tolerance.yml` is deleted. `fault-ci.test.sh` and
    `workflow-identity.test.sh` read the job in `cd.yml`; `Fault-Injection.md` names `cd.yml`.
    Done: `fault-tolerance.yml` is gone, `git grep fault-tolerance.yml` finds nothing outside this
    plan, actionlint passes, and `fault-ci.test.sh`, `workflow-identity.test.sh` and
    `ci-cd-determinism.test.sh` pass.
18g. Shared workflow names: `perf-leg.yml` is named "Shared Perf Leg WF" and `perf-trend.yml`
    "Shared Perf Trend WF", each opening with a short comment saying what it does and naming its
    callers (`perf-catchup.yml`, `perf-scaling.yml`, `perf-shapes.yml`, `perf-volume.yml`). Done:
    every workflow with `workflow_call` is named "Shared … WF" and its header names its callers,
    and `check-comments.test.sh` and actionlint pass.
18h. The machines' live count by phase: `liveTally` keeps a count for each phase beside the
    total, the walk names the phase as it starts (`runOnePhase` through `PhaseReadings`), each
    window keeps the phase current when it was due, and its answer or miss counts in that phase;
    `LiveFromMachine` carries `phases` (each phase's name, sent, confirmed and within 5 s) and
    `writeLiveFromMachine` prints a line for each. `scripts/loadtest-bundle-rows.sh` reads only the
    total. Test first, in `live_from_machine_test.go`: a window due in the return and answered
    after the inventory phase began counts in the return's part and not the inventory's. Done:
    that test fails before the change and passes after, and the loadtest package's tests pass.
18i. Why machines are turned away at hello, on the workstation:
    `~/.cache/opengate/burst-refusals/run.sh` walks the burst's return alone at production's
    memory and 0.125 of a processor, half production's share, since the workstation registers at
    twice the ARM runner's pace; a run whose register p95 reads under 50 s halves the share again.
    From the walk's start it takes a 90 s execution trace, goroutine dumps every 2 s and
    back-to-back 10 s processor profiles. From the trace it reads, for each finished handshake, how
    long the accept loop's goroutine waited to run and what ran meanwhile; from the harness, the
    machines refused and redialled (`retried_first_dials`). Done: the readings, and what held the
    loop while quic-go's 32 places filled, are written into this step.
18j. The machine listener in `server/internal/agentapi/server.go` (`AgentServer`'s
    `quic.Transport` setup and its `listener.Accept` loop) takes in every connection whose
    handshake quic-go finished, so quic-go's 32 places never fill, test first; ADR-131 says what
    the server does with a finished handshake. Done: the fix's rehearsal refuses no machine at
    hello, and step 19's run reads no `CONNECTION_REFUSED`.
19. The promise, by a fixed rule that leaves nothing to pick: a hand-run of `perf-shapes.yml` on
    commit 3c, its ARM burst leg read by job and step; `burst.yaml`'s `inventory_all_seconds`
    limit becomes that run's `inventory_stored_all_seconds` rounded up to the next whole minute,
    blocking; `burst_profile_test.go` holds it; ADR-044 names the store, the turns, the promise and
    the run that measured it. Done: that run reads `k6/journeys/log-page` `requests` 30 or more,
    the commit landing the promise is on `origin/dev`, and this plan is deleted in it with its
    `phases.md` row.

## Commits

1. c7be3be6 — steps 1-4, with the commit-check work and the two retired plans removed.
2. ee5c4233 — steps 7, 9, 10 and 12: the log pages, the store's memory test, the COPY store, the
   HTTPS-only downloads and the agent's `ed25519-dalek` 3.0.0.
3. 63cd4586 — steps 14, 14b, 14c and 15-18, with React Router 8.5.3 and cross-spawn 7.1.2.
3b. Steps 18b to 18h and the diagram checker's ws 8.23.1, after `/refactor` and the gauntlet.
3c. Step 18j.
4. Step 19, removing this plan, with its `phases.md` row.

## Done when

- The ARM burst leg stores all 4,000 inventories, keeps the live readings within their limit as the
  machine counts them, shows 30 or more log pages, turns no machine away at hello, and its minutes
  are the blocking limit in `burst.yaml`.
- Every leg holding the live row reads a share, from the machines or the server.
- A night the network drill does not start or finish sends its alert.
- An agent restarted with an unchanged list sends no list.
- This plan is deleted in the commit landing step 19, with its `phases.md` row.
