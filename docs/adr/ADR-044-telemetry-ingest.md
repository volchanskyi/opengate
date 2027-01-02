---
number: 44
title: The server writes telemetry, agents never do
---

# ADR-044 — The server writes telemetry, agents never do

## Context

Numeric readings need a time-series store and process listings need rows with a
tenant on them. Letting agents write to the metrics store directly would mean
giving every machine in every fleet a credential for it.

Once that was settled, the write path itself became the limit. Each connection
buffered its readings and wrote them through one of four shared slots when its
heartbeat came round, so a store that slowed down held up heartbeats and alerts
behind it, a fleet back from an outage competed with live readings for the same
slots, and nothing told a machine which of its minutes the store had actually
taken. A machine re-sent from fixed positions, a store that crashed lost what it
had accepted and not yet saved, and nobody asked for it again.

## Decision

**Agents send; the server writes.** Numeric samples go to VictoriaMetrics
through `server/internal/telemetry`. Agents hold no metrics-store credential.

**The tenant is resolved by the server, from the connection.** After handshake
the control path knows which enrolled device this is and therefore which tenant.
A tenant in the payload is ignored. Reads go through the same package, which
injects the caller's own tenant and rejects a caller-supplied one.

**One writer, two classes, one sender each.** Every connection hands its
readings to one server-wide writer
([`writer.go`](../../server/internal/telemetry/writer.go)) and returns to its
control loop at once, so a heartbeat or an alert never waits on the store. Live
readings and catch-up batches queue apart, each under a byte bound counted on
the encoded bytes it holds, and each class has a sender of its own, so a live
reading never waits behind a catch-up request
([`DefaultWriterConfig`](../../server/internal/telemetry/writer.go) holds the
bounds, the flush size and age, and the write timeout). Each reading is checked
and encoded once, when it is handed over
([`encode.go`](../../server/internal/telemetry/encode.go)); one the store would
refuse — not a number, infinite, a bad name — is dropped alone and counted, and
the rest of its message is written. The writer's goroutines are fixed whatever
the fleet size. Kubernetes gives each priority of API request seats a lower one
cannot take; one sender taking short catch-up requests in turn moved too few
readings for the catch-up promise.

**Every hand-off is answered once, after the store answers.** A live window the
store accepted is confirmed to the machine with `LiveWindowStored`, sent only to
a machine that advertises `LiveConfirmations`. A catch-up batch gets
`MetricBackfillAck` when every reading was stored or deliberately filtered, and
`DeferBackfill` with a retry time otherwise, within the writer's queue wait plus
its write timeout. A confirmation means accepted by the store, as Prometheus
remote write, vmagent and Datadog define it.

**Delivery is at least once.** A machine re-sends only what was never confirmed
([ADR-052](ADR-052-agent-local-store.md)); a repeat comes from an answer lost to a
cut link or a server fault, a machine crash before its next save, or a re-send
the server asked for. Every chart reads averages, lows and highs, so a repeat
changes none of them. Folding copies together in the store was not taken.

**Catch-up is admitted per batch, by the fill of its own queue.** A grant is
permission and a pace, and holds no place. A batch is taken when the machine holds
a grant, has no other batch in flight, its customer is inside its share, and the
catch-up queue is in normal mode
([`backfill_scheduler.go`](../../server/internal/agentapi/backfill_scheduler.go)).
Past the high mark the queue turns throttled until it drains under the low mark:
turns go to waiting customers in rotation, then to each customer's machines in
rotation, each customer always sending one batch a turn whatever its size, with
an overshoot charged to its later turns, so no number of waiting customers locks
one out. This is the Zabbix model, whose server stops taking proxy uploads at 80%
of its write cache and takes them one at a time until 20%. The same batch arriving
twice while queued joins the first and is written once. Each answer is counted by
kind in `opengate_edge_backfill_answers_total`.

**Catch-up runs beside the sign-in line.** A batch is admitted by its own queue
whether or not machines wait in the [sign-in line](./ADR-131-sign-in-line.md), so a
machine catches up as soon as it has signed in
([`backfill_scheduler.go`](../../server/internal/agentapi/backfill_scheduler.go)).
A batch told to come back is still received, unpacked and packed for the store
before its answer, and the agent sends it again one to two seconds later for as
long as it is told so
([`backfill_loop.rs`](../../agent/crates/mesh-agent/src/backfill_loop.rs)), so
holding every batch while anyone waits to sign in costs more than storing it. On
the workstation's catch-up leg at a quarter processor, holding read 2,500 of 4,000
machines signed in, 233 caught up and held batches taking up to 24% of the
processor; admitting read all 4,000 signed in at 26.4 a second, every machine
caught up within three minutes, and catch-up taking 5–9%.

**A turn request with no answer is asked again.** The agent waits a minute and up
to five seconds more for the answer to its request for a turn, then asks again for
as long as it stays connected, and logs each repeat with the count so far
([`backfill_loop.rs`](../../agent/crates/mesh-agent/src/backfill_loop.rs)); the load
harness does the same and counts the repeats in its bundle. The few seconds differ
from request to request, so a fleet that asked together asks again apart. gRPC,
Vector and Netdata each give a request a minute.

**A lost write is asked for again.** The server reads the store's start time
([`store_watch.go`](../../server/internal/telemetry/store_watch.go)); when it
changes, every connected machine that advertises `ResendRequests` is sent
`DeferBackfill` carrying the time to send again from, spread over a minute, and
a machine offline then is told once at its next connect while the server stays
up ([`resend.go`](../../server/internal/agentapi/resend.go)). When the live queue
drops a machine's readings, the writer notes that machine's first dropped minute,
and once the queue is under its low mark those machines alone get the same
request. A server that restarts together with the store cannot see the change, so
the seconds the store had accepted and not saved stay lost; the
[Device Health](../product/Device-Health.md#offline-machines-lose-nothing) chapter
says so. Netdata's central node asks each machine for what it lacks in the same
way.

**A message is measured before it is read.** The machine connection reads a
frame's declared length first and refuses one longer than the largest message a
machine sends, then reserves it from a reading allowance every connection shares
before allocating for it
([`read_allowance.go`](../../server/internal/agentapi/read_allowance.go)); a
reader past the allowance waits. Go's memory limit sits below the container's
([`memlimit.go`](../../server/internal/app/memlimit.go)), so the collector works
to the limit rather than to twice the live heap, and the allowance is a share of
that limit: a catch-up batch read costs about 3.3 bytes more for each byte while
it is decoded, and with 5,000 machines connected the server holds about 250 MB of
its 346 MiB limit, so a share that keeps a full allowance's four to six bytes a
byte inside the rest grows with the server rather than being chosen for one size.
Kafka bounds the bytes of requests it holds queued the same way. gRPC refuses an oversized
message from its length header the same way. A machine's log answer pages itself
to stay under the ceiling ([ADR-046](ADR-046-logs-stay-on-the-machine.md)).

**What the transport holds before a read is bounded too.** The allowance counts
bytes the server has read; the QUIC transport accepts a connection's whole
receive window before the server reads any of it. Each machine connection opens
with a small window and grows it, up to the largest message, only from a budget
every connection shares, which a connection keeps until it closes
([`receive_budget.go`](../../server/internal/agentapi/receive_budget.go)). The
budget is a share of Go's memory limit, as the allowance is. A machine sending
alone grows its window and sends a large message quickly; a whole fleet sending
at once waits at its opening window. At the default window of 512 KiB a
connection, 4,000 machines each sending a 1 MiB inventory parked more than the
server's memory in the transport and the server was killed; 4,000 opening
windows fit beside the connections themselves. Quinn's transport documentation
sizes its windows by the same rule: every connection at its full window fits in
memory.

**Inventories are sent in turns, and each is answered.** A machine with a changed
software list asks first; the server lets a few connections send at once and tells
the rest to ask again after a random whole number of seconds from one to thirty, the
sign-in line's draw
([`discovery_line.go`](../../server/internal/agentapi/discovery_line.go)). A place is
held from the grant until the store answers or the connection leaves, so a machine
that reconnects neither inherits a place nor strands one. A place whose list has not
arrived 60 s after its grant, the catch-up grant's lifetime, goes to the next machine
to ask, so a machine that stalls after its grant holds back no other; its late list
holds no place. A place whose list arrived is held through the store. The list is
stored under a limit of its own, longer than the two seconds an alert's write gets,
and answered stored, or send again when the store failed, ran past its limit or found
no free write slot, or when the machine sent without a place
([`conn_discovery.go`](../../server/internal/agentapi/conn_discovery.go)). A machine
that takes turns signing in whose device holds no list is asked for it. With every
list sent at once, each frame reserved its length from the reading allowance, which
serves readers in arrival order, so 4,000 inventories of 1 MiB kept every live
reading unread for twelve minutes on the workstation rehearsal. A capped wait would
send most of a waiting fleet back together; a random one spreads it, as in Amazon's
"Exponential Backoff And Jitter". A random start on the machine, Tactical RMM's way,
was not taken: it spreads a fleet's start, and leaves a server that is behind with no
say. Machines without the capability send as before and are answered nothing.

**How many lists are stored at once is measured.** The count of places in
[`discovery_line.go`](../../server/internal/agentapi/discovery_line.go) is the one whose
run stored the most lists a second among the runs keeping 99% or more of live windows
on time counted from the machine; a tie takes the smaller count, and with no run at
99% it is one. The runs were the workstation rehearsal of the burst profile at
production's limits, 4,000 machines each sending a list of about 1 MiB, the server
rebuilt for each count, on 2026-11-30:

| Places | Lists stored | Last stored at | Lists a second | Live windows on time |
|---|---|---|---|---|
| 1 | 4,000 of 4,000 | 1,200 s | 3.33 | 161,179 of 161,798, 99.62% |
| 2 | 4,000 of 4,000 | 810 s | 4.94 | 161,590 of 162,165, 99.65% |
| 4 | 4,000 of 4,000 | 765 s | 5.23 | 161,595 of 162,196, 99.63% |
| 8 | 4,000 of 4,000 | 805 s | 4.97 | 161,543 of 162,161, 99.62% |

Every count kept live readings on time, so four places, the fastest, is the count;
eight stored more slowly than four.

**A fleet's inventories are stored within twenty minutes.** The promise is the pace
measured on production's chip, written down by one rule: over 31 nights of the ARM burst
leg of `perf-shapes.yml` on the Neoverse-N2, through the COPY store and four places, with
the server at production's limits, the last of 4,000 inventories stored at 860 to 1,145 s
on unchanged storing code, and the limit is the slowest night, run 51154594876 at
1,145.0 s, rounded up to the next whole minute, 1,200 s
([`burst.yaml`](../../load/profiles/burst.yaml)). One night's reading spreads by a fifth
with how hard the runner holds the server to its processor, so the limit comes from the
spread, not from a single run. It blocks the night. An MSP's 4,000 machines back from a
release restart each send a changed software list, and every list is in the store before
the twentieth minute ends.

**Live readings keep 98.5% on time while a fleet's inventories are stored.** The burst's
live limit is the lowest share of live windows five ARM burst runs kept within 5 s through
the inventory phase, rounded down to the thousandth: 0.98977 (`perf-shapes.yml` run
47093016985), 0.99283 (47273428464), 0.98536 (47369797934), 0.99132 (47541291723) and
0.98963 (47605031858), so 0.985 ([`burst.yaml`](../../load/profiles/burst.yaml)). It blocks
the night; every other leg keeps 0.99. The late windows fall only among the inventories,
the return's own windows all on time in the last run, and what holds them on the ARM chip
is unmeasured: the workstation rehearsal at half production's processor kept 99.99%. A
technician watching a machine's live chart while 4,000 machines send their lists sees at
most 15 minutes in 1,000 arrive more than 5 s late.

**Erasure wins over a write in flight.** A write is registered, then its machine
checked against the deny-list, just before the request goes out; the erasure job
writes the deny-list entry, then waits for every write registered before it, and
only then deletes the machine's series
([ADR-054](ADR-054-data-lifecycle.md)).

**Live and catch-up produce the same numbers.** The live fold and the
reconnect-backfill roll-up share the window key and the arithmetic, so a reading
that arrived live and a reading filled in afterwards for the same dimension and
minute are equal and land in one series. A test asserts the two agree for every
dimension. Each machine sends its live window at a second of the minute taken
from its machine id, so a fleet that reconnected together still reaches the
server evenly, as Prometheus offsets each scrape target.

**A reading that could not be taken is absent, not zero.** Backfill leaves the
same gap. A partial window is discarded rather than emitted early, and a minute
that has not ended is never sent.

**Catch-up reaches back thirty days, the store's keep-time.** The server's floor,
the agent's and both stores' retention are one value, held equal by
[`catch-up-floor-parity.test.sh`](../../scripts/tests/catch-up-floor-parity.test.sh);
older history is answered and not written.

## Consequences

The promise the
[catch-up profile](../../load/profiles/catch-up.yaml) gates every night — live
readings in the store within 5 seconds during any catch-up, and 4,000 machines,
one server's ceiling ([ADR-131](./ADR-131-sign-in-line.md)), back from an hour's
outage all filled within 15 minutes — is a property of this
path, measured from the machines: a window counts on time when its
`LiveWindowStored` comes back within 5 seconds of the second it was due to leave
([`live_from_machine.go`](../../server/tests/loadtest/live_from_machine.go)). The
server's own receipt-to-acceptance figure sits beside it in the run's bundle; it
starts counting only once a reading is read, so a reading parked unread behind
other traffic never shows in it.

Drops are counted by reason and charted, so a regression here is visible rather
than absorbed; the monitoring stack raises no alert on a product reading. The
fleet-health badge reads a ten-minute lookback rather than an instant, so a gap
between low-rate summaries never blanks it.

**A reading of the health rates serves every page for 30 s.** One read of a
tenant's rates fills the badges of every fleet list and device page for 30 s
([`handlers_device_metrics.go`](../../server/internal/api/handlers_device_metrics.go)),
so the time-series store answers for the whole tenant at most twice a minute and a
badge can trail the machine's newest summary by that long. Read for each page, the
rates cost a quarter of the server's processor at 8,000 machines, the device page
paying for the whole tenant to show one badge. On the workstation's 8,000-machine
leg at 0.7 of a processor the shared reading took the fleet list's slowest 5% from
112 ms to 5.8 ms, the device page's from 104 ms to 2.5 ms, and the server from 71%
to 56% busy.

A completed catch-up session gives back what it took, held by
[`catchup_conservation_test.go`](../../server/tests/integration/catchup_conservation_test.go).
