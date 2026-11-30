# Catch-up waits while machines wait to sign in, and the rate written down

Status: draft. Open until settled with Ivan before each step (Ivan, modal, 2026-11-26): step 1's rate number, step 2's place for the hold, step 3's limit, step 4's cause and fix, step 5's cause and fix.

Split out of the fleet-return sign-in-rate plan when its commit 5 lands (Ivan, modals,
2026-11-25). That plan's readings and research travel here only as far as this work needs them.
The burst's memory fix, this plan's first step until 2026-11-27, is `burst-memory-fix.md` (Ivan,
modal, 2026-11-27).

## Why

- The ARM catch-up night on `47a7b90e` (2026-11-25) signed in 9.4 returning machines a second over
  the return's first 42 s, 16.5 a second while any waited; the server was throttled in 99% of its
  periods. Catch-up filled 4,971 of 5,000 machines in 1,535 s against the 960 s promise.
- The ARM catch-up night on 2026-11-27 (46040518476) read 17.6 sign-ins a second while any waited,
  3,990 of 4,000 caught up, and technicians' command p95 29.5 s, with the server at 98.6% of its
  processor.
- The workstation's processor profile from 2026-11-24, before technicians' requests waited: the
  fleet page 19-26% of the processor, catch-up 8-13%, sign-ins 1.5-5%. Technicians' requests now
  wait while machines do (ADR-131); catch-up does not.
- The ARM burst night of 2026-11-29 (46282682589, job 141408201694) lost 2 of 4,000 machines,
  each refused on both its dials with `read server hello: CONNECTION_REFUSED (remote)`: quic-go
  finishes the handshake, then refuses the connection when its 32 places for finished connections
  waiting on the server's `Accept` are full (`handleNewConn`, `protocol.MaxAcceptQueueSize`). The
  server was 99.9% busy; 85 first dials were refused and redialled (0 the night before on the same
  code and chip), and the return admitted 20.6 machines a second (51.3). The ARM catch-up nights
  of 2026-11-28 and 2026-11-29 lost 2 machines each the same way.
- How others do it: Datadog throttled backlog recovery after its 2023 outage "so old data does not
  preempt live data"; Netdata fills a returning child's gap on one thread by default; Kubernetes
  keeps node check-ins in a priority level of their own; EMQX caps the new connections a listener
  takes a second (`max_conn_rate`), so it starts no more handshakes than it finishes.

## Decided (Ivan, modals, 2026-11-25 to 2026-11-29)

- **Catch-up waits while any machine waits to sign in.** Example: after a data-centre restart an
  MSP sees its 4,000 machines online first, and their missing hour fills in after.
- **The rate promise is lowered to what the clean ARM run reads** on `db414772` (the harness holds
  the return's level, the legs at 4,000 machines), as long as it keeps 95% online within 3 minutes
  and all within 5 at 4,000 machines: at least 21 a second.
- Production's server keeps a quarter processor and 384 MiB, its ceiling about 4,000 machines
  (ADR-131). The rate rows stay filed beside an online time.
- The 8,000-machine volume leg's slow openings join this plan as step 4 (Ivan, modal, 2026-11-27).
- **The machines refused at hello join this plan as step 5, and the cause is found** (Ivan, modal,
  2026-11-29): the harness keeps its single redial, so a refusal stays visible on the night, and
  the server is fixed to take in every connection whose handshake it finished. Chosen over the
  harness redialling as the agent does, and over both.

## The code as it reads (2026-11-25)

- A turn request is always granted (`handleRequestBackfillSlot` → `BackfillScheduler.RequestSlot`,
  `server/internal/agentapi/`); each batch is admitted or told to wait in `Admit`, which reads a
  `headroom` signal (0..1) and the queue's fill.
- `AgentServer.MachinesWaiting()` (`sign_in_line.go`) is what the console line reads.
- The machine listener's loop (`AgentServer` `listener.Accept` in `server.go`) takes one
  connection at a time, starts its budget watch and hands it to a goroutine of its own; the
  server sets no `GetConfigForClient` or `ConnContext`, so a full accept queue is quic-go's only
  refusal.

## Steps, each test first

1. The rate number: read the hand-run catch-up (run 45740227880) and burst legs by job and step
   result and from their bundles; bring the reading to Ivan with the number it supports; write it
   into `catch-up.yaml`, `burst.yaml` (`sign_ins_per_second`), their profile tests and ADR-131's
   context line.
2. Catch-up waits: the batch admission tells a catch-up batch to wait while any machine waits in the
   sign-in line, with the retry time it gives today; live readings are never held. Where the hold
   sits (the headroom signal, `Admit`, or the turn grant) is read from the code first and brought
   to Ivan if more than one shape fits. Tests: a batch told to wait while a machine waits, admitted
   once the line empties (fake clock, unit); a live reading stored while the line is full
   (integration); the ARM night's fill and sign-in rate.
3. The return after the breakpoint ladder: its recovery check (`quic/register/recovery` in
   `breakpoint.yaml`) has failed every night since at least 2026-11-15 on five runner chips — sign-in
   p50 1,281-1,536 ms against 100, p95 8,071-8,809 ms against 500 since 2026-11-25 (Ivan, modal,
   2026-11-26: it joins this plan). Read how long each returning machine waited in the sign-in line
   against how long its sign-in took, from the leg's bundle; bring Ivan the cause and a limit built
   from the reading; write it into `breakpoint.yaml` and its profile test.
4. The 8,000-machine volume leg's slow openings (Ivan, modal, 2026-11-27): the fleet list's p95 read
   570 ms (limit 300) and the device page's 596 ms (limit 500) on an EPYC 9V74 runner (46042367389),
   46-72 ms on every Xeon 6975P night, 5.8 s on EPYC 7763, 3.7 s on Xeon Platinum; the medians are
   23-33 ms on every chip. Rerun the leg on the workstation at a slow runner's pace with the
   server's processor profile over it; find what the slowest 5% wait on (Go's collector, the
   numeric writer, sign-ins); bring Ivan the cause and its fix.
5. The machines refused at hello (Ivan, modal, 2026-11-29): rerun the burst's return on the
   workstation at production's limits with the server's processor profile and its goroutine
   profile taken while refusals happen, and count quic-go's refusals against the accept loop's
   pace; find why the loop falls 32 finished connections behind (the scheduler, Go's collector,
   the budget watch, the handshake load); bring Ivan the cause and its fix. Done: the fix's
   rehearsal refuses no machine at hello, and the next ARM burst and catch-up nights read no
   `CONNECTION_REFUSED`.
6. Docs: ADR-044 (catch-up), ADR-131 (who waits while machines do, and what the server does with a
   finished handshake), `Device-Health.md` if what a technician sees changes.

## Commits

1. Steps 1-6, after the clean run's reading and Ivan's numbers.

## Done when

- The ARM catch-up night passes `machines_caught_up`, `fill_seconds` and the written rate.
- The 8,000-machine volume leg's fleet list and device page hold their limits on every runner chip
  it lands on.
- The ARM burst and catch-up nights refuse no machine at hello.
- This plan is deleted in the commit landing its last step, with its `phases.md` row.
