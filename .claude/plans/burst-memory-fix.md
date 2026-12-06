# The burst's memory fix, and the minutes its inventories take

Status: active. Commit 3e carries step 18u (the sign-in batch left out wherever live minutes run), step 18v (the agent's host mutation shard split in two), step 18w (a question's label carries no marker), step 18x (the log-page count's limit of 28) and step 18y (the inventory promise of 1,020 s); every point is settled (Ivan, modals and messages, 2026-12-04), and it lands through `/refactor` and the gauntlet. Commits 1 to 3d landed (c7be3be6, ee5c4233, 63cd4586, 0fd9d432, d929c355, 78c4db76), and step 19's ARM hand-run on commit 3e decides commit 4, which removes this plan.

Split out of `catch-up-waits-for-sign-ins.md` as its step 1 (Ivan, modal, 2026-11-27), so a commit
can name an active plan while that plan's later steps wait on readings. That plan's step 5, the
machines refused at hello, moved here as steps 18i, 18j and 18m (Ivan, modal, 2026-12-01).

Three numbers in this plan come from runs, each by a fixed rule stated in full where it is used, so
none is a choice left to the work: `discoveryStoresAtOnce` (step 17's rule over its four
workstation runs), the processor share step 18i's rehearsals run at (step 18i's rule over its own
runs' register p95) and `burst.yaml`'s `inventory_all_seconds` limit (step 18y's rule over the ARM
hand-run on commit 3c). Step 18m's rehearsals were judged by a fixed rule too.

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
  refused none, their register p95 28 s against the ARM run's 53.8 s. Step 18i found what holds
  the loop.
- Commit 3c's CI run 47092474453 failed only on Config Lint's "Run shell behavioural tests":
  `pentest-review.test.sh` fails where Semgrep is missing, since 3c turned its skip into a
  failure, and Config Lint never installed Semgrep, so CI had never run the test. The image build
  and CD were skipped, so `dev` deployed nothing. The nightly review read only timed runs, so it
  did not list the failure; step 18l makes it read CI, the image build and CD.
- The ARM hand-run on commit 3c (`perf-shapes.yml` 47093016985) turned no machine away and stored
  every inventory, its last at 960.000240966 s, and kept 160,154 of 162,424 live minutes within
  5 s as the machines counted them, 0.98602: in the return 1,664 of 2,296 sent were answered and
  632 never were; in the inventory phase 160,127 of 160,128 were answered and 1,637 of them late.
  The server stored every reading it received within 5 s.
- The hand-run on 535860b6 (47273428464, job 144841321172, 2026-12-04) read 603 return minutes
  never answered and 158,909 of 160,055 inventory-phase minutes within 5 s, 98.92% in all. The
  night of 2026-12-04 (47369797934, job 145169293026) read 578 never answered and 157,659 of
  160,001, 98.20% in all.
- Why the return's first minutes go unanswered: a walk with `-default-telemetry` sends a health
  summary and a host metric window at sign-in (`emitDefaultTelemetry` in
  `server/tests/loadtest/soak_telemetry.go`). With `-live-every` the machine's first live minute
  follows within 10 s, and the server's ten-second floor between one machine's metric windows
  drops it as `interval_floor`, unanswered. The workstation check of 2026-12-04
  (`~/.cache/opengate/floor-check/run.sh`, 400 machines with live minutes) read 62
  `interval_floor` drops and 62 windows never answered.
- The sign-in batch came with the soak (c2885b55), and every leg passes `-default-telemetry` on the
  same harness line; a leg without live minutes has it as its only live reading.
- With the floor's drops answered, the 3c run reads 0.98991, the hand-run on 535860b6 0.99294 and
  the night of 2026-12-04 0.98559. The rest are late inventory-phase minutes, where a machine's
  live minute waits for its own inventory's write.
- Every ARM run since commit 3c stored its last inventory inside 1,020 s: 960.0 s on 3c
  (47093016985), 910.0 s on 535860b6 (47273428464) and 950.0 s on the night of 2026-12-04
  (47369797934), each storing 4,000 of 4,000.
- The night's log-page count read 29 against 30 on 2026-12-04: the journey joined the walk 1 s in,
  so `scripts/loadtest-k6-run.sh` trimmed the 30 s return to 29 s at one page a second, and every
  page asked for opened. The journey looks for the walk's start every 2 s, so it joins up to 2 s
  late on any night.
- The nightly mutation run 47260633007 (2026-12-04) cut the shard `rust-agent-host` (423 mutants)
  at the 90-minute job cap on an AMD EPYC 7763, its mutants' tests taking 100 to 122 s against 65
  to 76 s on the Intel runners of the six nights before, which finished in 50 to 58 minutes.
  `mesh-agent`'s cost of 154 thousandths of a minute a mutant was read on Intel; the EPYC 7763
  needs at least 213.
- `.claude/rules/decision-questions.md` puts `(Recommended)` on the first option's label, while
  the modal check refuses brackets, so a modal following the rule is refused.

## Decided (Ivan, modals and messages, 2026-11-27 to 2026-12-04)

- **Fix: a shared budget.** Each machine connection opens with a 16 KiB window (stream and
  connection) and grows, to at most 1 MiB, only by drawing on one budget for the whole server, 5% of
  Go's memory limit like the read allowance, handed back when the connection closes.
- **The inventory promise is the pace measured, written down by one rule** (Ivan, modal,
  2026-11-27): `burst.yaml`'s `inventory_all_seconds` limit is the `inventory_stored_all_seconds`
  the ARM burst leg reads on its hand-run on commit 3c, rounded up to the next whole minute
  (1,234 s becomes 1,260 s), and it blocks (step 18y).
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
- **The agent takes `ed25519-dalek` 3.0.0** (Ivan, modal, 2026-11-29), in commit 2:
  RUSTSEC-2026-0620 (curve25519-dalek 4.1.3's AVX-512 backend) is fixed only in curve25519-dalek
  5.1.0, which `ed25519-dalek` 3 pulls. The existing signature tests in
  `mesh-agent-core/src/update.rs` (good, tampered, wrong key, bad hex) cover it, so no new test is
  added.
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
  administrator technician and the drill's alert; the promise lands in commit 3e (step 18y), and
  commit 4 removes this plan.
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
- **Sixty-four tasks stand ready to take connected machines in** (Ivan, modals, 2026-12-02: "drop
  the wait and find another, simpler solution", then "64 ready tasks"): the copy of quic-go keeps
  its release's refusal past 32 finished connections, and the machine listener keeps 64 tasks
  waiting in `listener.Accept` in place of one. quic-go hands a finished connection straight to a
  task already waiting before it uses one of its 32 places, so a held-back server takes in 32 plus
  the tasks waiting when the hold-up began: 33 with one task, 40 with 8, 96 with 64 (measured
  2026-12-02 on a 32-place channel whose woken receivers never ran). Step 18i saw up to 40
  connections finish in one hold-up at the ARM runner's pace and up to 93 at slower shares. 64
  waiting tasks held 96 KB of stack, measured the same way. Chosen over one task for each machine a
  server is promised (4,000, about 11.5 MB) and over a task started by each secure set-up (a count
  following the rush, but each new task needing processor time to be waiting before its machine
  finishes). Every fix outside quic-go is a count of tasks waiting before the hold-up begins; the
  wait was the only fix with no count. No new test: a test would have to starve the server of
  processor time on purpose, and a machine refused on a night shows by name in that run.
- **The wait leaves the copy** (Ivan, modal, 2026-12-02: "Cut the change off"): the copy's branch
  `opengate/v0.65.0-memory` ends again at 59620069, the commit `server/go.mod` names, so a later
  update of the copy cannot bring the wait back unseen. Done 2026-12-02 through GitHub's API.
- **The 64 tasks are saved on the runs at production's pace** (Ivan, modal, 2026-12-02: "Save the
  64 tasks now", chosen over two more overloaded pairs and over keeping quic-go's refusal): step
  18m's rule broke only on its overloaded run's repeat connections, 966 machines that redialled
  after a timeout with none refused, an item no overloaded run could meet; that run also signed in
  764 machines in 180 s against the one task's 3,800. Step 19's ARM run judges the change on
  production's chip.
- **A failed listener ends the server** (Ivan, modals, 2026-12-02: "let's search for the simplest
  solution out there", then "Stop, as quic-go's own does", chosen over handing the error back
  alone and over pausing between tries): each task stops on any error from `Accept` other than its
  context ending, `ListenAndServe` returns the first, and `cmd/meshserver/main.go` exits on it as it
  does for its web ports, so the supervisor starts the server again. quic-go's own HTTP/3 server
  stops on any such error, and quic-go gives one only once the listener has closed; Go's issue
  35131 shows a server left running with no listener.
- **A test closes the server's port under it** (Ivan, modal, 2026-12-02: "Pass the open port in",
  the simplest found, chosen over leaving `main.go` out of the coverage count and over logging the
  failure and carrying on): `ListenAndServe` opens the port and passes it to `serve`, which serves
  on any port it is passed, as Go's `net/http` (`ListenAndServe` and `Serve`) and quic-go's HTTP/3
  server are built. A failed port shows nothing by itself while the web console answers, so a
  change swallowing the failure again would pass unnoticed; the test closes its own port under
  `serve` and reads the stop within 5 s, naming `net.ErrClosed`. Before it the coverage guard read
  9 of 13 changed lines run, against its floor of 82 in 100.
- **The server closes the port it opened** (Ivan, modal, 2026-12-02: "Close it in this change",
  the simplest found, chosen over a change of its own): quic-go leaves open a port it is passed,
  so `ListenAndServe` closes it when `serve` ends, as Go's `net/http` `Serve` closes the port it
  was given. A test opening the same port after a stop failed with "address already in use"
  before the close and passes after; a port left open shows nothing until something opens it
  again, so a change dropping the close would pass unnoticed.
- **The hand-run load test chooses its size and its split** (Ivan, in the session and modals,
  2026-12-01 to 2026-12-03, folding the draft `load-test-one-size.md` into this plan; "this change
  must affect load-test.yml only"): `load-test.yml`'s `agents` is a choice of 500, 1000, 2000 or
  4000, default 500, and the `normal` profile's phases scale so its steady phase holds that many,
  its warm-up half and its drain none; `fixture` keeps its name and offers `even` or `lopsided`,
  default `even`, with a site per 50 devices sized from `agents`. The `agents` description reads
  "Devices the steady phase holds connected. The run warms up for 1 minute with half of them,
  holds them all for 8 minutes while technicians work, then drains for 30 seconds. The nightly
  runs 500, and only a run of 500 split evenly enters the nightly trend." The `fixture`
  description reads "How devices divide between customers: even across 5 to 8, or one customer
  holding 80%. Each site holds 50 devices." Neither says which sizes have run against staging
  (Ivan, 2026-12-01). No profile or nightly changes: the 05:00 run's defaults plan the fleet
  `small` plans. No new test, by the harness test rule below: the planner's entry point and the
  scaling are glue.
- **Only the nightly's own fleet enters the load-test trend** (Ivan, modal, 2026-12-03: hand runs
  skip publishing except the default, since "the hand run won't write data based on another
  configuration"): the publish job runs only for 500 devices split evenly, the gate runs only when
  the publish job ran, and the alert reads the load-test job's own result for any other run. Such
  a run shows its numbers in its own job, and its profile's limits still judge it.
- **Every decision question offers the simplest solution** (Ivan, in the session, 2026-12-02:
  "decision-questions.md must mention to add the simplest solution in its research and then
  provide it among the options to act on"): `.claude/rules/decision-questions.md`'s research
  section says the research looks for the simplest solution, the least to build and keep, and that
  it is one of the options, saying it is the simplest found; the second model's check on every
  modal in `.claude/settings.json` gains a seventh item refusing a question without that option.
  No new test: the second model reads every modal before it opens.
- **A decision question has a fixed layout** (Ivan, modals and messages, 2026-12-02): "Problem:"
  with the number that shows it, then "Blocker:", and nothing more, since the options are the
  choice; options of 2 to 5 words with a summary of one or two sentences and a side panel of
  headed blocks (What it does, Good, Bad, Who does it this way, Speed, Upkeep, Test where an
  option adds one, What you'd see); sentences of at most 20 words and one comma, with no brackets
  or semicolons; the project's own names for things, and only what is new explained.
  `.claude/rules/decision-questions.md` holds it, and the second model's prompt on
  `AskUserQuestion` in `.claude/settings.json` checks it. No new test: the second model reads
  every modal before it opens.
- **Each rule lives in one file** (Ivan, in the session, 2026-12-02: "all rules"): CLAUDE.md is an
  index; the state files' rules, the docs rules and the after-work list point at their rule files;
  ADRs' live state is written in `plans-and-adrs.md` alone; `git.md`'s push, `tdd.md`'s order and
  `tool-versions.md`'s floating toolchains point at `refactor.md` and `tooling.md`; and
  `refactor.md`'s "Multi-PR rollouts" goes, since the commit guard never honoured its exception.
- **Caches are reclaimed at every session start** (Ivan, in the session, 2026-12-02):
  `posttooluse-cache-clean.sh` also cleans on `SessionStart` unless a build runs, registered in
  `settings.json`, and `cache-hygiene.md` names its three triggers.
- **No test for a hook, skill or script** (Ivan, messages and modals, 2026-12-02): every test that
  feeds a hook, skill or script made-up input goes with its fixtures, the 14 Go tests under
  `scripts/` among them, and a file that also checks the real repository keeps that check. A check
  of the repository, a check of the infrastructure, and a check's demonstration of its own logic
  stay. Each switch a script carried only so a test could swap in a fake goes with the test. The
  shell-test runner drops its per-test job files and keeps its check that a test leaves the
  repository unchanged. The write guard refuses a Go, Python or JavaScript test beside a hook,
  skill or script, and a shell test whose added lines run one on made-up input; it has no test of
  its own. `test-value.md` and ADR-098 hold the rule.
- **A harness unit test covers complex harness code** (Ivan, messages and modals, 2026-12-03:
  "only write unit tests selectively for complex logic in any load/performance/resilience/other
  automation or test framework/test harness, while skipping them for simple glue code", enforced):
  a unit test in a folder of `scripts/lib/harness-dirs.sh` calls a harness function with six or
  more paths through it, as PMAT counts them (Ivan: "pmat already scores code complexity"),
  itself or through a helper in a test file. CRAP's line of 30, used by Crap4j and NDepend, needs
  no test for five paths or fewer. A test is judged by its own calls, since following calls down
  passes almost every test through a shared name. A test reading committed files outside its
  folder checks the repository and stays: the load profiles, the shipped binary's dependencies,
  the agent's and the protocol's files. `scripts/harness-test-check.py` checks it at write time
  through the write guard and over every harness test as a gauntlet step, and the 674 harness
  tests are judged in this commit: 235 call complex harness code, 13 check the repository, and
  426 go, among them the three new load-test tests and three that ran the clean-up script on a
  stand-in database.
- **The scanners that ask for tests skip the harness folders** (Ivan, in the session and a modal,
  2026-12-03: "drop test harness and automation from the scanner scope", then "Test-pushing
  scanners only"): the TDD gate reads them as neither source nor test, Sonar and the Go coverage
  floor read the server's test kits as test code beside `testutil`, and nightly mutation testing
  leaves them out. PMAT still grades their code.
- **The Semgrep rule test stays, and Config Lint installs Semgrep** (Ivan, modals, 2026-12-03,
  asking first whether the test is needed, then "Keep and install Semgrep", chosen over deleting
  the test and over moving it to Semgrep's own test mode): `pentest-review.test.sh` holds each of
  the six rules in `policy/semgrep/` to firing on its bad sample and staying silent on its good
  one; a rule that stops matching makes the pen-test gate pass every commit, which reads as clean
  code. Config Lint runs `bash scripts/install-semgrep.sh`, the Pen-Test Gate job's own install,
  before its shell tests: about 21 s, measured from that job's install step in 47092474453. The
  test takes 1.9 s. No new test.
- **The review hook has 30 s, and a fetch cut short holds** (Ivan, modal, 2026-12-03: "Allow 30
  seconds", chosen over reading the steps through each run's REST job list within 8 s): today's
  fetch read 3.8 s and the GraphQL query with every job's steps 4.3 to 5.9 s for three runs,
  against the session-start hook's 8 s, and a cancelled hook leaves the old due list, so an empty
  one would lift the hold unseen. `settings.json` gives `session-start-nightly.sh` 30 s, and
  `fetch` writes `unreachable` into `nightly.due` before its first GitHub call. With the three run
  lists read at the same time the fetch reads 4.7 to 5.2 s with two such runs to read.
- **The review's reading is written in its rule and skill alone** (Ivan, in the session,
  2026-12-03: the sentence added to `CI-Pipeline.md` "doesn't make any sense" and "doesn't belong
  there either"; ADR-123 "is also the wrong place", since "it has nothing to do with alert
  delivery"; "it doesn't belong in adr since it is a developer workflow improvement and not a
  product or infrastructure feature"): `CI-Pipeline.md` and ADR-123 stay as they are, and no ADR
  is added.
- **Developer workflow leaves the ADRs** (Ivan, in the session and a modal, 2026-12-03: "strip
  other adrs from similar statements (developer workflow)", "adr 132 is under question", then
  "Every local-only step", "Delete it, why to rule" and "Ride 3d"; and "developer workflow details
  must never be added to existing ADRs or new ADRs in the future. They are not part of the product
  or infrastructure the product runs on or CI/CD"): every ADR drops the session review, the
  commit's records, write-time hooks, plans and questions, and every mention of the gauntlet or
  the pre-commit run; a CI check stays described. ADR-132 is deleted with its index row, and each
  removed why moves into its rule file. `plans-and-adrs.md` states the rule.
- **A sweep holds the ADRs to it** (Ivan, modal, 2026-12-03: "A sweep over the ADRs", chosen over
  rule text only): `scripts/tests/adr-scope.test.sh` fails an ADR paragraph naming the gauntlet,
  the pre-commit run, a commit, push or write guard, the refactor gate or marker, the nightly
  review, session start, `.claude/hooks/` or `.claude/skills/`, Claude Code or `AskUserQuestion`.
  Workflow text reached the ADRs in at least five commits since 2026-10-27 with nothing flagging
  it, so the failure would otherwise pass unnoticed.
- **The live-state gate reads the rule and skill files** (Ivan, in the session and a modal,
  2026-12-03): Ivan pointed to a sentence of history in `test-value.md` that no check had caught,
  then chose "Wider scope only", over also failing dates, commit hashes and run ids.
  `scripts/tests/docs-live-state.test.sh` reads `.claude/rules/` and `.claude/skills/` beside
  `docs/`, and skips `docs-live-state.md` and `code-comments.md`, which quote the refused phrases
  as their subject. The rule's "Applies to" names the rule and skill files. No new test: the
  existing gate reads 29 more files.
- **The diagram checker takes dompurify 3.5.1** (Ivan, modal, 2026-12-03: "Take dompurify 3.5.0",
  chosen over 3.4.18 alone), in commit 3d: 3d's gauntlet refused GHSA-qm7q-q8h9-jg8q (dompurify
  3.4.17, medium, fixed from 3.4.18), and GHSA-hrxw-jjj6-2g2j, high, the same flaw in its template
  cleaning, is fixed only from 3.5.0; both were published 2026-12-03. dompurify reaches
  `tools/mermaid-validate` only through mermaid, which accepts any 3.x from 3.4.12, so the
  checker's lockfile alone moves, to the 3.5 line's newest patch, 3.5.1. The diagram check reads
  13 of 13 diagrams valid in 0.75 s, and the checker's audit finds nothing. No new test: the audit
  fails a lockfile left on 3.4.
- **Commit 4 waits for the lost minutes** (Ivan, modals, 2026-12-04: "Find lost readings first",
  then "Fix then hand-run"): commit 3e lands the fix for the return's unanswered minutes, and an
  ARM hand-run on it decides commit 4. Chosen over writing the promise from the 3c run alone.
- **The sign-in batch is left out wherever live minutes run** (Ivan, modal, 2026-12-04: "Drop it
  with live minutes", the simplest found, chosen over live minutes on every leg and over a drop
  row): `emitDefaultTelemetry` sends the health summary alone when the walk sends live minutes,
  and every other leg keeps the batch, its only live reading. No new test: the change is harness
  glue of five paths or fewer, and the floor check reads it.
- **The promise rides commit 3e** (Ivan, in the session, 2026-12-04: "that's okay to move minor
  commit 4 items to commit 3e instead", then "this one time"): `burst.yaml`'s 1,020 s blocking
  limit, `burst_profile_test.go`, ADR-044's paragraph and `Non-Functional-Testing.md`'s sentence
  land in commit 3e as step 18y, since every ARM run since 3c stored its last inventory inside
  1,020 s. Commit 4 keeps this plan's removal and its `phases.md` row, which the hand-run on 3e
  still decides.
- **A run under 0.99 holds commit 4** (Ivan, modal, 2026-12-04): the hand-run on commit 3e lands
  commit 4 only with the live share at 0.99 or more; under it this plan's status becomes
  `blocked`, and the run's late-minute readings are written into Why.
- **Commit 3e stays before commit 4** (Ivan, modal, 2026-12-04: "Keep commit 3e"): the hand-run
  tests only code pushed to `dev`, and commit 4 rests on its reading. Chosen over finding the late
  minutes first and over folding 3e into commit 4.
- **The agent's host mutation shard splits in two** (Ivan, in the session, 2026-12-04: "split the
  rust shard instead", chosen over retrying a speed job's way past the EPYC 7763): `rust-agent-logs`
  takes `host_logs.rs`, `logs.rs` and `event_watch.rs` (151 mutants) and `rust-agent-host` keeps
  the rest (272), the way `rust-agent-loops` was split out (bca1bcc1). `mesh-agent`'s cost reads
  213 thousandths of a minute a mutant, 90 minutes over 423 mutants on the EPYC 7763; the halves
  project 32 and 58 minutes and `rust-agent-loops` 49, against the budget of 72. No new test: the
  workflow's "Project every shard against the job cap" step and `mutation-workflow.test.sh` read
  the shard list.
- **A question's label carries no marker** (Ivan, modal, 2026-12-04: "Rule drops the marker"): no
  option label carries "(Recommended)"; the first option's summary opens with "Recommended." when
  there is one, after "Simplest found." when both apply, and neither counts among the summary's one
  or two sentences. The `AskUserQuestion` prompt's check 1 in `.claude/settings.json` says the
  same. No new test: the second model reads every modal before it opens.
- **The log-page count allows a two-second join** (Ivan, modal, 2026-12-04: "Allow a two-second
  join", the simplest found, chosen over joining the walk to the millisecond and over leaving the
  limit): `burst.yaml`'s `k6/journeys/log-page` `requests` limit reads 28 and
  `burst_profile_test.go` holds it. The count measures pages asked for, so no product fault hides
  behind the lower number. No new test.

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
    `online_all_seconds` number (machines refused at hello, steps 18i and 18m); return 62.9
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
18b. The live row — landed in 0fd9d432: `scripts/loadtest-bundle-rows.sh` reads the
    `catchup/live/drain` row's `within_5s_share` from `.live_from_machine` when the bundle carries
    it, else `.live_acceptance.within_five_seconds` over `.live_acceptance.received`; a new case in
    `scripts/tests/loadtest-bundle-rows.test.sh` deletes `live_from_machine` from the full bundle
    and reads the server's 0.992; one sentence in `Non-Functional-Testing.md`'s burst leg says so.
    Done: `loadtest-bundle-rows.test.sh` passes (63 of 63), and the new case fails on commit 3's
    script.
18c. The harness advertises `DeviceLogs` — landed in 0fd9d432: `agentCapabilities` in
    `server/tests/loadtest/agent.go` appends `protocol.CapDeviceLogs` when `opts.answerLogPulls`,
    its comment naming it. Done: the loadtest package's tests pass, and step 19's run reads
    `k6/journeys/log-page` `requests` 28 or more.
18d. CI's downloads — landed in 0fd9d432: `ci.yml`'s "Install gitleaks", "Install hadolint" and
    "Install helm, kubeconform, conftest" source `scripts/lib/download.sh` and call
    `download <url> <file>` for each of the five, with no curl of their own; the versions stay
    where they are. Done: `grep -n curl .github/workflows/ci.yml` finds none in those three steps,
    actionlint and `tool-version-parity.test.sh` pass, and commit 3b's CI run 46780816849 passed
    Config Lint.
18e. The tries fold into their callers — landed in 0fd9d432:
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
18f. The fault drill in `cd.yml` — landed in 0fd9d432: `staging-fault-drills` becomes a job of
    its own with `fault-tolerance.yml`'s `drill` job's `runs-on`, `environment`,
    `timeout-minutes`, `outputs`, `env` and steps, the scenario read from
    `vars.STAGING_FAULT_PROFILE || 'pod-delete'` and the build under test from
    `needs.resolve-tag.outputs.image_tag` through the job's `env`, its secrets named directly, and
    `concurrency: fault-tolerance-staging` on the job; its `needs` and `if` are unchanged.
    `fault-tolerance.yml` is deleted. `fault-ci.test.sh` and `workflow-identity.test.sh` read the
    job in `cd.yml`; `Fault-Injection.md` names `cd.yml`. Done: `fault-tolerance.yml` is gone,
    `git grep fault-tolerance.yml` finds nothing outside this plan, actionlint passes, and
    `fault-ci.test.sh`, `workflow-identity.test.sh` and `ci-cd-determinism.test.sh` pass.
18g. Shared workflow names — landed in 0fd9d432: `perf-leg.yml` is named "Shared Perf Leg WF"
    and `perf-trend.yml` "Shared Perf Trend WF", each opening with a short comment saying what it
    does and naming its callers (`perf-catchup.yml`, `perf-scaling.yml`, `perf-shapes.yml`,
    `perf-volume.yml`). Done: every workflow with `workflow_call` is named "Shared … WF" and its
    header names its callers, and `check-comments.test.sh` and actionlint pass.
18h. The machines' live count by phase — landed in 0fd9d432: `liveTally` keeps a count for each
    phase beside the total, the walk names the phase as it starts (`runOnePhase` through
    `PhaseReadings`), each window keeps the phase current when it was due, and its answer or miss
    counts in that phase; `LiveFromMachine` carries `phases` (each phase's name, sent, confirmed
    and within 5 s) and `writeLiveFromMachine` prints a line for each.
    `scripts/loadtest-bundle-rows.sh` reads only the total. Test first, in
    `live_from_machine_test.go`: a window due in the return and answered after the inventory phase
    began counts in the return's part and not the inventory's. Done: that test fails before the
    change and passes after, and the loadtest package's tests pass.
18i. Why machines are turned away at hello, on the workstation — done 2026-12-01:
    `~/.cache/opengate/burst-refusals/run.sh <label> <share>` walks the burst's return alone at
    production's memory and a share of a processor, and from the walk's start takes a 90 s
    execution trace, goroutine dumps every 2 s and back-to-back 10 s processor profiles. The first
    run takes 0.125, half production's share, since the workstation registers at twice the ARM
    runner's pace. Each later run's share is halfway between the last run's and the nearest share
    on the other side of the ARM run's register p95, 53.8 s: after a run reading under 50 s,
    halfway down toward the last share that read over 60 s (half its own while none has); after a
    run reading over 60 s, halfway up toward the last share that read under 50 s (production's
    0.25, which read 28 s in step 17, while none has). The runs stop at the first reading from 50
    to 60 s or at the third run, and the run read is the one whose register p95 is nearest 53.8 s.
    From the trace it reads, for each finished handshake, how long the accept loop's goroutine
    waited to run and what ran meanwhile; from the harness, the machines refused and redialled
    (`retried_first_dials`). Every run is on 0fd9d432.
    - `half`, 0.125: register p50 19.7 s and p95 170.5 s, over 60 s; 2,370 of 4,000 machines
      signed in, and 1,630 failed: 647 dial timeouts, 585 hello timeouts, 229 refused at hello
      (`CONNECTION_REFUSED`), 167 "stream accept failed" and 2 others; `retried_first_dials`
      2,826; the processor limit held the server back in 7,581 of the run's 7,785 periods of
      100 ms. Its trace: the accept loop took 6,465 connections, ran 2 µs for each at the median
      (29 µs at the 99th percentile), and sat waiting in `Accept` 84.9 of the 90 s. Of the 5,445
      times a finished handshake woke it, it ran within 1 ms 5,387 times, from the slot the Go
      scheduler keeps for the goroutine woken last on a processor. 41 times it waited 18 to
      594 ms: in each, 27 to 1,213 other goroutines were woken on the same processor after it, the
      slot going to each in turn and the loop to the back of the run queue, and 107 to 2,839
      goroutines ran before it, while the processor limit held the server back for most of each
      100 ms. 235 refusals, 187 of them while the loop was woken and not yet running (98 ms at the
      median, 496 ms at most) and 161 inside those 41 waits, up to 66 in one second. What ran in
      those waits: TLS handshakes 30.8%, quic-go's connection loops 24.6%, the trace's own writer
      13.3%, the server's per-connection sign-in 12.4%, the profile server 5.8%, the garbage
      collector 4.1%.
    - `three-sixteenths`, 0.1875, halfway up from 0.125 toward 0.25: register p50 21.5 s and p95
      116.0 s, over 60 s; 3,726 of 4,000 signed in, and 274 failed: 97 dial timeouts, 81 refused
      at hello, 79 hello timeouts and 17 "stream accept failed"; `retried_first_dials` 1,357; held
      back in 4,617 of 4,785 periods. Its trace: 12,021 connections taken, 2 µs each at the median
      (26 µs at the 99th percentile), the loop waiting in `Accept` 84.4 of the 90 s; of 10,393
      wakes it ran within 1 ms 10,319 times; 36 times it waited 16 to 295 ms, 28 to 912 goroutines
      woken on its processor after it and 85 to 3,228 running before it, with up to 66 handshakes
      finishing in one wait. 325 refusals, 231 while the loop was woken and not yet running
      (107 ms at the median, 626 ms at most) and 101 inside those 36 waits, up to 93 in one
      second. TLS handshakes 36.5%, connection loops 24.8%, the garbage collector 11.2%, sign-in
      6.8%, the trace's writer 5.0%, the profile server 3.2%.
    - `seven-thirtyseconds`, 0.21875, halfway up from 0.1875 toward 0.25, the run read: register
      p50 20.6 s and p95 53.3 s, inside 50 to 60 s, so the runs stopped; 4,000 of 4,000 signed in
      and none failed; `retried_first_dials` 30; held back in 3,038 of 3,309 periods; its verdict
      failed only on retained goroutines, 0.82 an operation. Its trace: 11,015 connections taken,
      2 µs each at the median (17 µs at the 99th percentile), the loop waiting in `Accept` 88.9 of
      the 90 s; of 10,543 wakes it ran within 1 ms 10,519 times; 8 times it waited 65 to 107 ms,
      24 to 715 goroutines woken on its processor after it and 38 to 2,076 running before it, with
      up to 40 handshakes finishing in one wait. 21 refusals, every one while the loop was woken
      and not yet running (9.5 ms at the median, 99 ms at most), 15 inside those 8 waits, in two
      bursts of 6 and 15; every refused machine's single redial was taken in. TLS handshakes
      32.8%, the garbage collector 26.8%, the profile server 13.7%, sign-in 11.9%, connection
      loops 7.9%, the trace's writer 6.2%.
    - What held the loop, at every share: no work of its own, which takes microseconds a
      connection. It waits when goroutines woken after it on the same processor take the slot it
      was woken into, and the processor limit stretches that wait past the time 32 more handshakes
      take to finish; quic-go then refuses every finished connection past its 32 places. At ARM's
      pace each refused machine's redial was taken in here; the ARM runs lost 0 to 3 whose redial
      was refused too.
18j. A finished handshake waits for `Accept` in the copy of quic-go — built 2026-12-01, then
    dropped (Decided, 2026-12-02): copy commit 11907b06 made `handleNewConn` wait for `Accept` in
    place of refusing past 32 places, with `TestServerAcceptQueue` and
    `TestServerAcceptQueueOverflow` rewritten, and passed quic-go's `pull_request` jobs. Its three
    rehearsal pairs at 0.21875 with step 18i's probes refused no machine at hello, and read 95%
    signed in within 95.5, 86.7 and 56.0 s with the wait against 53.3, 53.3 and 53.7 s without.
    The branch was cut back to 59620069 (Decided); `server/go.mod`, ADR-037 and `decisions.md`'s
    other rows stay as committed.
18k. Why machines came online slower with the wait — done 2026-12-02:
    `~/.cache/opengate/burst-refusals/kept/pair-line.sh N` for N = 1 to 3, each one run on
    59620069 (`line-base-N`) and one on 11907b06 (`line-wait-N`) at 0.21875 through
    `run-line.sh`, which walks the return with no trace, profile or dump and reads the sign-in
    series every second for 180 s. The machine was quiet throughout.
    - Register p95 43.4, 28.9 and 28.7 s without the wait, 28.7, 28.7 and 29.8 s with it; the
      server's own count reached 95% signed in at 72, 69 and 70 s without, 67, 68 and 70 s with;
      sign-ins 45.4, 48.2 and 46.2 a second without, 47.1, 49.6 and 48.1 with; "come back later"
      3,711, 3,202 and 3,360 without, 2,932, 2,818 and 3,280 with; `retried_first_dials` 0, 13 and
      3 without, 0, 0 and 0 with. All 4,000 machines signed in in every run.
    - The line's room while it turned machines away read a median of 1,061 to 1,123 without and
      1,097 to 1,189 with, so a shrinking line feeding more turn-aways did not show. In every run
      sign-ins fell to 8 to 40 a second while handshakes ran at 120 to 190 a second, and rose to
      about 110 a second once they eased.
    - The finding: with no probes the wait is not slower. Step 18j's slow runs all carried the
      trace, the dumps and the profiles, which took 5 to 13% (the trace's writer) and 3 to 14%
      (the profile server) of the server's share in step 18i; the session log shows nothing else
      ran during those walks. Why the probed runs read slower with the wait is not shown.
    - Done: these readings, and the modal to Ivan (2026-12-02), whose answer is in Decided.
18l. The nightly review reads CI, the image build and CD — landed in 78c4db76:
    - `scripts/nightly-review.sh fetch` writes `unreachable` into `nightly.due` before its first
      GitHub call, then reads the timed runs as before.
    - It reads the REST run lists `actions/workflows/<file>/runs` of `ci.yml` (branch `dev`,
      event `push`), `build-image.yml` and `cd.yml` at the same time, the 10 newest of each, and
      keeps each workflow's newest run whose status is `completed` and which `nightly.reviewed`
      does not hold. The list's own `status=completed` filter missed run 47092474453 an hour after
      it finished, so the script filters for itself.
    - It makes one `gh api graphql` `nodes` call over those runs' `node_id`s, reading each check
      run's id, name and conclusion, its steps' names and conclusions, and its annotations' levels
      and messages. Each finding gives a due line: a job that failed, timed out, could not start or
      was cancelled; a failed step in a job that passed; a warning or failure annotation. A notice
      gives none. The line is `<run id>.<job id>.<n> <workflow file> <kind> <job name>: <text>`,
      its text on one line and cut at 160 characters.
    - `done` accepts a finding's line as it accepts a run's, its first word answered, and records
      `<run id> <workflow file>` once for each run its findings came from.
    - `.claude/settings.json`: `session-start-nightly.sh`'s `timeout` is 30.
    - `.github/workflows/ci.yml`: Config Lint runs `bash scripts/install-semgrep.sh` in a step of
      its own before "Run shell behavioural tests".
    - `.claude/rules/nightly-review.md` ("What is due", its title, the review's first rule and a
      "Why" section), `.claude/skills/nightly-review/SKILL.md` (a step reading a finding: its job's
      log, the same job's earlier runs, what changed), CLAUDE.md's row, and the hold's and the
      session-start hooks' wording. No ADR and no page under `docs/` (Decided).
    - No new test: the script is proven by its run at every session start, under the rule of
      step 18r.
    - Done: the review of 2026-12-04 listed and recorded the newest CI run's Rust Tests warning,
      the image build 47260046074 and CD 47260949719.
18m. Sixty-four tasks stand ready to take connected machines in (Decided):
    - `server/internal/agentapi/server.go`: `machineTakersWaiting = 64`, commented with why;
      `serve` starts that many `takeMachines` tasks through a `sync.WaitGroup`, each running
      `listener.Accept`, `s.receive.watch` and `go s.accept`, and returns the first task's error
      once all have ended; a task ends when its context does, and on any other error from
      `Accept`. `cmd/meshserver/main.go` exits on the agent server's error.
    - The port passed in (Decided): `ListenAndServe` resolves and opens the UDP port, closes it
      when `serve` ends, and passes it to `serve(ctx, port net.PacketConn)`, which builds the TLS
      and QUIC configuration, the transport, the listener, the helper and the tasks.
    - Tests, in `server_test.go`, each failing before its part: `TestServeStopsAndSaysWhyWhenItsPortCloses`
      closes the test's own port under `serve` and reads its stop within 5 s naming
      `net.ErrClosed`; `TestListenAndServeFreesItsPortWhenItStops` opens the stopped server's
      address again (it failed "address already in use" before the close);
      `TestListenAndServeRefusesAnAddressItCannotOpen` reads "resolve addr" for an address with no
      port and "listen udp" for a port another socket holds. `newAcceptEnvTuned`'s clean-up in
      `server_accept_test.go`, which fails a listener still running 5 s after its context ends,
      names its ready tasks in that failure.
    - ADR-131's first Decision paragraph, "Sixty-four tasks stand ready to take connected machines
      in", holds the cause, the hand-off's 33, 40 and 96, the 96 KB, the rehearsals and the stop on
      a closed listener. Its `decisions.md` row reads "64 waiting tasks take connected machines in;
      sign-ins run a few at once per processor, the rest wait connected in customer turns up to 30
      s of the measured pace, then come back later; consoles wait".
    - Rehearsals through `~/.cache/opengate/burst-refusals/run-line.sh`, done 2026-12-02:
      - `ready-base`, one task, 0.1875: 3,833 of 4,000 signed in; 7 refused at hello after their
        redial, 94 dial timeouts, 46 hello timeouts, 20 "stream accept failed";
        `retried_first_dials` 1,021; "come back later" 16,760; register p95 98.9 s; 95% signed in
        by the server's count at 179 s.
      - `ready-64`, 64 tasks, 0.1875: 3,852 of 4,000; none refused at hello, 53 dial timeouts, 65
        hello timeouts, 30 "stream accept failed"; `retried_first_dials` 966; "come back later"
        43,617; register p95 167.2 s; 764 signed in by the server's count at 180 s.
      - `ready-64-1` to `-3`, 64 tasks, 0.21875: 4,000 of 4,000 each; none refused;
        `retried_first_dials` 0, 0 and 0; register p95 28.7, 28.7 and 29.3 s; 95% signed in at 68,
        68 and 68 s; "come back later" 2,931, 2,937 and 3,270.
    - The rule set before the runs (no `CONNECTION_REFUSED` and a `retried_first_dials` of 0 in
      every run on 64 tasks, at least one refused on `ready-base`, each 0.21875 run at 95% by 79 s)
      broke only on `ready-64`'s 966 redials, all after timeouts; it went to Ivan, who chose to
      save the change (Decided).
    - Done: the Go tests of `internal/agentapi`, `cmd/meshserver` and `tests/integration` pass, and
      every changed line of `server.go` runs under a test.
18n. The load test's choices (Decided):
    - `server/tests/loadtest/fixture.go`: `PlanFixtureFor(devices, split, seed)` and `PlanFixture`
      share `planFleet`, the accounts following the device count (5 below 2,000, 20 from it);
      `profile_vocabulary.go` names `FixtureSplit` (`even`, `lopsided`).
    - `profile.go`: `Profile.ScaleToPeak(peak)` sets each phase's connected level in proportion,
      so the highest holds `peak`.
    - `main.go` and `workload.go`: the flags `-fixture-split`, sized from `-agents`, and
      `-peak-agents`; `-fixture-size`, which only `load-test.yml` passed, goes.
    - `.github/workflows/load-test.yml`: the two choice inputs with their descriptions and
      defaults, `-peak-agents` and `-fixture-split` passed through the step's `env`; the publish
      job runs only for 500 and `even`, the gate only when the publish job ran, and the alert reads
      the load-test job's result for any other run.
    - `docs/infrastructure/Non-Functional-Testing.md` names the two flags and the two choices.
    - Done: actionlint passes on `load-test.yml`, the loadtest package builds with vet and
      staticcheck clean and its tests pass, and neither description says which sizes have run
      against staging.
18o. The simplest solution in every question (Decided): `.claude/rules/decision-questions.md`'s
    "Research comes before the options" gains the bullet on the simplest solution, and the
    `AskUserQuestion` prompt hook in `.claude/settings.json` gains check 7, "One option of each
    question is the simplest solution the research found, and says it is." Done: `settings.json`
    parses as JSON, and the next modal passes the second model's check.
18p. The question layout (Decided) — done: `.claude/rules/decision-questions.md` rewritten whole,
    and the `AskUserQuestion` prompt in `.claude/settings.json` checks its nine items. Done:
    `settings.json` parses, and every modal since 2026-12-02 passed the check before it opened.
18q. The rules in one place and the session-start clean (Decided) — done: CLAUDE.md,
    `plans-and-adrs.md`, `editing-and-scope.md`, `docs-live-state.md`, `git.md`, `tdd.md`,
    `tool-versions.md`, `tooling.md` and `refactor.md`; `posttooluse-cache-clean.sh`, its
    `SessionStart` entry in `settings.json`, and `cache-hygiene.md`. Done: `check-doc-links`,
    `state-index-density` and `docs-seam` pass, and a session start cleans the caches.
18r. No test for a hook, skill or script (Decided) — done: the test files and their fixtures go,
    the files that also check the real repository keep only those checks, the scripts lose their
    test-only switches, and `scripts/shell-quality.sh` loses its per-test job files. The write
    guard refuses new ones through `.claude/hooks/lib/script-test.py`, which reads the shell syntax
    tree through `shell_tree.py` and the content a write leaves through `resulting.py`;
    `test-value.md`, ADR-098 and the docs that named a removed test follow. Done: every shell
    test passes through `scripts/shell-quality.sh test` with none changing the repository, and the
    guard's split modules find the same lines as before the split in all 278 shell tests at HEAD
    and on disk.
18s. The harness test rule and the scanners (Decided) — done:
    - `scripts/lib/harness-dirs.sh` lists the harness folders; `scripts/harness-test-check.py`,
      over `scripts/lib/pmat_functions.py`, judges a test; the write guard runs it on a harness
      test's would-be content, and the gauntlet runs it over every harness test after the PMAT
      step.
    - 426 harness tests go, with the 35 test files they emptied and `agentRoster.size`, which only
      they called.
    - `scripts/tdd-check.sh` reads the harness folders as neither source nor test;
      `sonar-project.properties` excludes `testvm`, `testreaper` and `faulttest` with their
      reasons; the Go coverage lists in `ci.yml` and the gauntlet leave out the four test kits;
      `scripts/lib/mutation-shards.sh` and `server/.gremlins.yaml` leave every harness folder out,
      and `go-observability-harness` becomes `go-observability` in `mutation.yml` and
      `mutation-workflow.test.sh`.
    - `test-value.md`, `tdd.md`, CLAUDE.md, ADR-098, ADR-122, `Testing.md`.
    - Done: the sweep passes; a glue test is refused at write time and a test of six-path code
      passes; the harness packages' tests pass with vet and staticcheck clean;
      `mutation-workflow.test.sh` and the coverage exclusion guard pass; and every new or changed
      Python file grades 80 or more on PMAT.
18t. Developer workflow leaves the ADRs — landed in 78c4db76:
    - ADR-123 loses "Reading the runs" and its index clause; ADR-080 loses "How a decision is
      reached before work starts", its model-check consequence and its index clause; ADR-098,
      ADR-125, ADR-012, ADR-019, ADR-020, ADR-027, ADR-029, ADR-088, ADR-091 and ADR-126 lose
      their gauntlet, pre-commit, write-time hook and local-scan text, their CI checks kept.
    - ADR-132 and its `decisions.md` row are deleted; `phases.md`'s "Commit and session checks"
      row links the four rule files in place of the three ADRs; `CI-Pipeline.md` drops its
      ADR-123 link beside the review.
    - The whys move into the rules: `refactor.md`, `nightly-review.md`, `decision-questions.md`,
      `plans-and-adrs.md` and `sonarcloud.md` each gain a "Why" section their header links;
      `coverage-exclusions.md` names the fourth exclusion list; `test-value.md` takes the write
      guard's measurement.
    - `plans-and-adrs.md`'s ADR section states the rule and names `adr-scope.test.sh`, which is
      executable and listed in CLAUDE.md's row for the rule.
    - The live-state gate (Decided): `scripts/tests/docs-live-state.test.sh` also reads
      `.claude/rules/` and `.claude/skills/`, skipping `docs-live-state.md` and
      `code-comments.md`; `docs-live-state.md`'s "Applies to" and Exceptions, ADR-080's sentence
      on the gate's scope, and the lines of the `wiki-audit` and `backend-audit` skills the gate
      refused follow.
    - Done: `adr-scope.test.sh` passes on the stripped ADRs and finds 6 lines in `HEAD`'s ADR-123;
      `docs-live-state` passes over 60 files, 29 of them rules and skills; `check-doc-links`,
      `state-index-density` and `check-comments` pass.
18u. The sign-in batch is left out wherever live minutes run (Decided), in commit 3e:
    - `server/tests/loadtest/soak_telemetry.go`: `emitDefaultTelemetry` sends `buildHealthSummary`
      alone when `opts.liveEvery` is above zero, and the health summary with the host metric
      window otherwise; its doc comment says so.
    - `server/tests/loadtest/main.go`: the `-default-telemetry` description names the health
      summary and the host metric window, the two it sends, and says a walk with live minutes
      sends the health summary alone.
    - `docs/infrastructure/Monitoring.md`'s load-driver paragraph says the same of
      `-default-telemetry`.
    - No new test (Decided).
    - Done: `~/.cache/opengate/floor-check/run.sh` on the change reads 0 `interval_floor` drops
      and every live window answered; the loadtest package builds with vet and staticcheck clean
      and its tests pass.
18v. The agent's host mutation shard splits in two (Decided), in commit 3e:
    - `scripts/lib/mutation-shards.sh`: `rust-agent-logs` joins the Rust shard list beside
      `rust-agent-host`, its package `mesh-agent`, its units `host_logs.rs`, `logs.rs` and
      `event_watch.rs` under `crates/mesh-agent/src/`; `rust-agent-host` keeps `rest`;
      `mesh-agent`'s cost reads 213, its comment naming the 90-minute cap over 423 mutants on the
      EPYC 7763.
    - `.github/workflows/mutation.yml`: the matrix gains `{ language: rust, shard:
      rust-agent-logs }`.
    - `scripts/tests/mutation-workflow.test.sh`: `meaningful_rust` gains `rust-agent-logs`.
    - Done: `cargo mutants --list` reads 151 mutants for the new shard's files and 272 for
      `rust-agent-host`; `scripts/mutation-shard-budget.sh` projects every Rust shard at or under
      72 minutes; `mutation-workflow.test.sh` and actionlint pass.
18w. A question's label carries no marker (Decided), in commit 3e:
    - `.claude/rules/decision-questions.md`, "How a question is laid out": the label bullet reads
      "Each option has a label of 2 to 5 words, with no marker"; the summary bullet adds that the
      first option's summary opens with "Recommended." when there is one, after "Simplest found."
      when both apply, and that neither counts among its sentences.
    - `.claude/settings.json`: the `AskUserQuestion` prompt's check 1 says the same.
    - Done: `settings.json` parses as JSON, and the next modal passes the second model's check with
      "Recommended." opening a summary and no marker on any label.
18x. The log-page count allows a two-second join (Decided), in commit 3e:
    - `load/profiles/burst.yaml`: the `k6/journeys/log-page` `requests` limit reads `min: 28`.
    - `server/tests/loadtest/burst_profile_test.go`: the `k6/journeys/log-page|requests` entry
      reads 28.
    - Done: the loadtest package's tests pass with `TestTheBurstProfileHoldsTheNightToBothCases`
      reading 28, and the shell tests that read the profiles pass.
18y. The inventory promise (Decided), in commit 3e, by a fixed rule that leaves nothing to pick:
    `burst.yaml`'s `inventory_all_seconds` limit is the ARM hand-run on commit 3c's
    (47093016985) `inventory_stored_all_seconds`, 960.000240966 s, rounded up to the next whole
    minute, 1,020 s, and it blocks.
    - `load/profiles/burst.yaml`: the `quic/inventory/inventory` `inventory_all_seconds` row reads
      `max: 1020` and `blocking: true`, its comment naming the rounding.
    - `server/tests/loadtest/burst_profile_test.go`, test first: the blocking limits hold
      `inventory_all_seconds` at 1,020, and the promise falls inside the 40-minute phase; the
      read of the row as watched goes.
    - ADR-044: a paragraph, "A fleet's inventories are stored within seventeen minutes", names the
      store, the turns, the promise and run 47093016985.
    - `docs/infrastructure/Non-Functional-Testing.md`'s burst leg says the profile holds the
      minutes to the pace production's chip measured.
    - Done: the test fails on the profile before the change and passes after, the loadtest
      package's tests pass, and `check-doc-links` passes.
18z. Commit 3e — steps 18u to 18y with this plan, through `/refactor` and the gauntlet. Done: the
    commit is on `origin/dev`.
19. The hand-run on commit 3e: `perf-shapes.yml` on `dev`, its ARM burst leg read by job and step.
    Commit 4 lands only when that leg reads the live `within_5s_share` 0.99 or more,
    `k6/journeys/log-page` `requests` 28 or more, `inventory_all_seconds` within 1,020 s and no
    `CONNECTION_REFUSED`; it removes this plan, and `phases.md`'s "Numeric ingest and catch-up" row
    names the inventories stored in turns. A share under 0.99 holds commit 4: this plan's status
    becomes `blocked`, and the run's return and inventory-phase readings are written into Why.
    Done: commit 4 is on `origin/dev`.

## Commits

1. c7be3be6 — steps 1-4, with the commit-check work and the two retired plans removed.
2. ee5c4233 — steps 7, 9, 10 and 12: the log pages, the store's memory test, the COPY store, the
   HTTPS-only downloads and the agent's `ed25519-dalek` 3.0.0.
3. 63cd4586 — steps 14, 14b, 14c and 15-18, with React Router 8.5.3 and cross-spawn 7.1.2.
3b. 0fd9d432 — steps 18b to 18h and the diagram checker's ws 8.23.1.
3c. d929c355 — steps 18i to 18k and 18m to 18s: the 64 ready tasks in `server.go`, the port
    passed in and closed on stop, the exit in `main.go`, the three port tests and the covering
    check, ADR-131 and its decisions row; the load test's choices; the question rule's simplest
    solution and its layout; the rules in one place and the session-start clean; no test for a
    hook, skill or script; the harness test rule and the scanners; the draft
    `load-test-one-size.md` removed, folded into this plan; and this plan.
3d. 78c4db76 — steps 18l and 18t: the nightly review reading CI, the image build and CD, the
    review hook's 30 s, Config Lint's Semgrep install, the ADRs stripped of developer workflow with
    their sweep, and the live-state gate over the rule and skill files; the diagram checker's
    dompurify 3.5.1; with this plan.
3e. Steps 18u to 18y: the sign-in batch left out wherever live minutes run, the agent's host
    mutation shard split in two, the question label without its marker, the log-page count's
    limit of 28 and the inventory promise of 1,020 s; with this plan.
4. Step 19: this plan removed, with its `phases.md` row.

## Done when

- The ARM burst leg stores all 4,000 inventories, keeps the live readings within their limit as the
  machine counts them, shows 28 or more log pages, turns no machine away at hello, and its minutes
  are the blocking limit in `burst.yaml`.
- No machine's first live minute is lost to the server's ten-second floor.
- Every leg holding the live row reads a share, from the machines or the server.
- A night the network drill does not start or finish sends its alert.
- An agent restarted with an unchanged list sends no list.
- The nightly review lists what CI, the image build and CD found, and `dev`'s CI passes.
- Every Rust mutation shard projects inside its budget at the slowest chip's cost.
- No ADR names a developer-workflow step, and the sweep holds it.
- No rule or skill file narrates what changed, and the live-state gate holds the phrases it knows.
- The question rule and the modal check agree on the recommended option.
- This plan is deleted in commit 4, with its `phases.md` row.
