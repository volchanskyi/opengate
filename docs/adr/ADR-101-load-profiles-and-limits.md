---
number: 101
title: One measurement, one limit, one file
---

# ADR-101 — One measurement, one limit, one file

## Context

The numbers a night was judged by were spread between the profile, the
regression script and the workflow. Two of them could disagree and nothing said
which was authoritative.

## Decision

**The profile is the only home for the numbers.** The script keeps the method —
how a window median is taken, how a tolerance is applied — and none of the
values.

**A measurement carries one limit that can fail a night, and any number of marks
that only report.** Two ceilings on one measurement means one of them is
decorative.

**Every row of every summary carries an expected value against its actual.** A
limit either fails the night, or, declared `blocking: false`, is watched: past it
the row reads over and the night goes on. A profile that declares a measurement
`ungated` is refused by the harness
([`profile.go`](../../server/tests/loadtest/profile.go)), so no row reads "no
limit". A number with no expected value is a number nobody reads. A slowest-tail
(p99) line is watched and every other limit fails the night, except where a rule
below names a watched one. A limit can be watched below a processor share
(`blocking_from_cpus`), as on the scaling sweep's starved rungs, and can follow
another limit (`follows`), reading pass or over beside it, as the catch-up's
batches told to wait sit beside its fill promise.

**A fleet arriving at once is held to its arrival, not to each machine.** When a
whole site's machines come back together, the night holds 95% of them online
within 3 minutes of the return's start and every one within 5, none refused, and
watches each machine's own sign-in. A server signs a returning fleet in at a
rate: at a quarter processor 5,000 machines came online at about 46 a second, the
whole fleet in 198 s, with each machine's sign-in a median of 22 s. EMQX promises
connections a second and Netdata's parent admits one child every few seconds;
neither promises every client online within seconds of a whole fleet arriving.

**A phase climbs from the level the last one asked for.** The fleet keeps the
machines still waiting to sign in, so a return slower than its phase is read to its
end and the next phase offers only what it adds
([`safety.go`](../../server/tests/loadtest/safety.go)). k6 starts each stage where
the last stage's target ended; a generator that eases off when the system slows
hides the slowness it was sent to measure.

**The server's and the database's levels are watched at 80% of their own
allowance.** Their processor and memory rows read pass/over against 80% of each
one's own cap, and are compared with their own nights in the trend
([ADR-038](./ADR-038-ci-trend-store.md)): a level moves with the runner as much as
with the code, so it explains a night rather than deciding it.

**A profile's version is its load's.** `version:` names what the profile offers —
its phases, fixture and safety — and rises when that changes; its limits change
without it. Past nights are matched by name and version, and
[`profile-load-version.test.sh`](../../scripts/tests/profile-load-version.test.sh)
pins each version's load, so a load changed without its version fails.

**Limits are read where both halves of the night exist**, so a limit cannot be
compared against a measurement taken somewhere else.

**A limit names a measurement that can actually be produced where the run
happens.** A ceiling on something nothing there measures never fails. A sign-in
limit therefore sits on a phase that climbs past the one before: the harness dials
only to climb, so a phase that holds or sheds machines starts no sign-in, and the
profile check refuses a limit there by the phase's name
([`profile_gates.go`](../../server/tests/loadtest/profile_gates.go)). A wave limit
likewise sits on a profile with a measured phase, the one phase that counts a wave,
and the same check refuses one on a profile that marks none.

**A limit names something the system decides, not something the profile
declares.** A walked profile paces its own arrivals, so a floor under the rate
machines turn up at measures the profile. What the system decides there is
whether the machines asked for arrived, which the error rate holds, and how long
the server took over each, which its own registration timing holds.

**A measurement nobody has a reading for is watched before it is enforced.** A
limit set from a belief rather than from nights of readings fires on the
measurement's own noise the first time it is able to fire, and a limit everybody
has learned to ignore protects nothing.

**A limit is bracketed by nights of the load its leg offers, and a leg whose
load changes re-earns its limits.** They are two halves of one statement, and
leaving the second unsaid cost a red night that read like a product regression.
The volume family's registration ceiling of 500 ms was bracketed by four nights
reading 396 to 482 ms; the family then began offering the technician load its
profiles declare, and its largest leg went to 4,510 to 5,773 ms across the next
four, with the target's processor use going from 38–62 to 85–87 per cent. Its
two smaller legs carry the same technician load and read 6.5 and 5.0 ms, so the
step is the venue at the top of a sweep driven to what it has been shown to
hold, not the write path. A limit inherited across that change is a limit on an
experiment that is no longer being run, and it says nothing about the one that
is.

**At a venue's ceiling the tail is the queue, so what is held there is the
middle case.** The two are readings of one operation and they separate as the
target runs out of processor: at 87 per cent of one, two valid runs an hour
apart under identical load read tails of 5,773 and 9,443 ms — with the second's
99th reaching the histogram's last boundary, where a reading stops being a
measurement — while their middle cases read 239 and 255, beside a 220 from a
third. Nothing about the server moved between them. A ceiling wide enough not to
fire on the tail's spread is one that cannot fire on anything, so the tail is
watched and the middle case carries the limit that fails the night. What
the leg still owes at that ceiling is that its machines arrive, which its
aggregate holds at nought, and the shape across the family's legs is what the
family is for.

**A verdict is never stricter than the figure that decides whether the leg
measured anything.** `safety.max_error_rate` is what a run stops itself at, and
it is also what decides whether a phase measured its target at all — so a limit
below it can fail a leg the run has already certified as a valid measurement, and
the whole band between the two reads that way.

The scaling family's bottom rung is where that showed. It runs the server on a
quarter of a processor at 95.6 per cent busy, which is the only place here
deliberately driven past saturation while still judged on whether its machines
arrived; held at nought it discarded two nights running, for one machine in two
thousand and then for two. The rung's own curve says why a machine gave up there
— 6.5 seconds to list the fleet at a quarter of a processor against 17
milliseconds at a half — and an unmeasured leg silently flattens the curve it is
part of, which is the outcome the family exists to avoid. Its arrival limit is
now half of that profile's own write-off line: stated as a share of it rather
than independently, so the two cannot come to disagree.

Four other profiles hold the same measurement at nought and keep it. What
distinguishes this one is the venue, not the number — volume-8000 holds nought at
eight thousand machines on 87 per cent of one processor and its machines keep
arriving.

**A watched limit is set or removed once the nights it was waiting for exist.**
The endurance run's 2,000 ms connect ceiling was reported rather than enforced
while the leg began offering the technician load its profile declares, since the
figure had been bracketed by nights with nothing beside the fleet at all. The
night that settles it has run: 4 hours 44 minutes, valid, 38,481 completed
operations against 2,750 before sessions were added, no errors, no goroutine
growth, and machines connecting in 2 ms. Three orders of magnitude clear, which
says the technician load is not what moves the connect path — so the figure
carries across unchanged and is enforced.

**A technician-side figure travels as an offer, never as an achievement**, until
something on that side measures it.

**A profile that declares technician load runs somewhere that offers it.** Both
halves, because the profile declares both: the journeys are a rate of screens
opened and the sessions are a count held open. A capacity ladder that opens no
session finds the load a server gives out under for a load nobody runs — a
technician remoted into a machine is the expensive thing the product does, and
the rung it would give out at is not the rung the run reports. `peak` and `spike`
declared twenty held sessions apiece at a venue that installed no generator;
they now run one. `breakpoint` is the one still short, deliberately: a hundred
and sixty sessions on top of sixteen thousand machines on a shared runner is a
generator cost to read before the leg offers it, and the harness reports its own
headroom on every leg, so the reading is takeable.

**Where a night has no browser-side half to join, its limits are read off its
own evidence.** Every profile but the staging night's runs on a throwaway
stack, and the join that builds canonical rows out of a browser-side export and
the machine-side output happens on that night and nowhere else — so every limit
the rest declared was read by nothing, whether or not a generator ran beside
their fleet. The
evidence bundle is turned into the same canonical rows and handed to the same
one evaluator; a second evaluator would be a second set of numbers to keep
level. The reader emits only the series a limit names, the two sides are held
level in both directions by a sweep, and a bundle it cannot read refuses rather
than answering with an empty set — an empty set is a night where every limit
passed for want of anything to compare.

**A limit sits inside the range the generator can drive.** A floor on a rate is
a statement about the system only where the generator is capable of exceeding
it; where it is not, it is breached on every run ever taken and says nothing —
the same shape as a limit on a measurement nothing produces, one field over. The
relay path was held to five requests a second by a generator holding five
sessions, each making one request and then waiting a full second: five a second
is its arithmetic ceiling, reachable only against a server that answers in no
time. Five nights read 4.926 to 4.935 against a server opening a session in
4.9 ms. A sweep now computes each session-driven scenario's ceiling from the
sessions the profile declares, the requests a journey makes and the pause it
takes, and refuses a floor at or above it; how far underneath a floor sits is a
judgement about the server, made in the profile with the nights on record beside
it.

**A night that crossed a limit is red.** A breach is a finding about the system,
so the night fails and its rows still enter the trend — but the verdict was
worked out, written into the night's record and then returned as nought, so five
nights recorded themselves as failed and reported success. One of them was
carrying four registration limits held against a measurement that came back
empty on every run ever taken. A failed night now exits on its own code, which
the workflow passes through, and the reasons are printed as errors rather than
as warnings nobody reads.

**A limit is read off a run that measured something.** The bundle carries the
run's verdict beside its numbers, so where the verdict is invalid those numbers
are readings of something else and the limits over them decide nothing. They are
still printed — the leg is red on the verdict's account, and a reader who can see
the figures should say what they were — but a leg whose fleet count had been
refused reported a registration tail of 4.6 seconds against a limit of 500 ms as
its headline, on a profile that had read 396 ms the night before. The rows
reader, the evaluator and that rule are one script the four venues share, so a
pair spelled out in four workflow steps is not four places to keep level.

**A limit sits inside the range its instrument can report.** Registration timing
is a bucketed histogram, so a tail past its last finite boundary was never kept
and is reported at that boundary, marked in the bundle as past the scale. The
reading is then a floor, which fails a ceiling below it correctly and can never
rise to meet one at or above it — so no registration limit may sit at or above
the histogram's last boundary, and a sweep holds the profiles to the buckets the
server declares
([`registration_pool.go`](../../server/internal/metrics/registration_pool.go)).
The scale reaches a minute because the busiest runner-hosted legs register in
ten seconds and more.

**A mark that only reports never fails a night.** The run's completeness check
prints it as a notice: the profile's limits are what decide.

**A load generator's script holds no number.** The k6 scenarios carried pass
marks of their own — request, page and relay times, a failure rate — which were a
second home for numbers that belong in the profile, and whose breach line said
neither which mark, nor the reading, nor whether it mattered. Each script names
its measured phase's sub-metrics only in marks that cannot fail
([`exportOnly`](../../load/k6/lib/profile.js)), since k6 exports a tagged
sub-metric only when a mark names it, and k6's failed-mark exit is an error that
names the scenario
([`loadtest-k6-run.sh`](../../scripts/loadtest-k6-run.sh)).

**A night's summary states each limit beside its reading.** Every bundle-based
run — the load test, each performance leg, the endurance run — and the
network drill and the benchmark write one table of *measurement, expected,
actual, result*, where the result is a pass, a failure (enforced) or an overrun
(watched)
([`run-summary.sh`](../../scripts/run-summary.sh),
[`summary-table.sh`](../../scripts/lib/summary-table.sh)). Every run shows its
error rate, and the server's and the database's average processor and memory use
over the measured phase, each as a share of its own cap. A reading that was not
taken is written as not read, never as nought. Each column heading and each
metric word (p50, p95, p99, error rate, throughput, Service Level, not read)
carries its explanation in plain words as hover text, so the summary is its
title and its table, with no legend under it.

**A measurement a family exists to drive past carries no ceiling.** The ladder
climbs until arrivals fail, so its aggregate share of machines that did not get
in is the finding rather than a fault: any ceiling it could pass is one it
passes by not finding an answer. What is worth holding there is whether the
system came back, which is the recovery phase rather than the whole walk, and
the per-phase ceiling the run's own verdict applies already holds it. The ladder
marks its recovery measured, so the technicians' times, the server's and the
database's load and the returning wave are read over that one window, as Gatling's
and k6's stress-test guides read a recovery. The
measurement is declared deliberately unlimited with that reason written beside
it, because a measurement in neither list reads from the outside exactly like
one nobody decided about.

**A held rung keeps the ordinary promises up to one server's fleet.** That
fleet is what one server at production's size holds, the fleet the catch-up leg
runs ([`catch-up.yaml`](../../load/profiles/catch-up.yaml),
[`loadtest-profile.sh`](../../scripts/lib/loadtest-profile.sh)), and the
ladder passes it by design. The breakpoint's trend check judges the machines a
ladder held against its median up to the same fleet
([`perf-regression-check.sh`](../../scripts/perf-regression-check.sh)), so a ladder
that held 8,000 on a night its chip usually holds 12,000 passes with its count
reported. A rung past it that stays inside `gave_out` is
reported against the same marks, as the rung that gave is. The venue's record
([`loadtest-venue-ceilings.sh`](../../scripts/lib/loadtest-venue-ceilings.sh))
sizes the volume leg instead. The 8,000 rung lost no machine on a Xeon 6975P-C
or an EPYC 9V45, and lost 0.18-0.53% of its machines on a Xeon 8573C and an
EPYC 9V74, dials refused and enrolments answered "request timeout", so a promise
held past one server's fleet failed on the runner's chip rather than the product.

### The sweeps

**A phase says how hard the target worked**, read from the target's own
processor counter rather than inferred.

**The generator declares its own share** and runs inside a processor allowance
of its own, so a squeezed generator reports its own starvation rather than
answering wrongly. Its fingerprint is that allowance rather than the box, and
each phase reads its room over the phase's own window as well as the run
reading it across the whole walk: a ladder is mostly its quiet bottom rungs, so
the whole-run figure says little about the rung that gave. Each phase also
counts the datagrams each end's kernel dropped at a full receive buffer, which
is where a machine's packets go missing before either process sees them.

**The breakpoint leg's technicians hold an allowance of their own.** Its walk
reaches 12,000 machines, and the technician generator's memory grows with the
fleet it reads. Measured apart on the workstation, it held 3.4 GB at the 4,000 rung
and passed 6 GB at 8,000, while the harness held 0.6 and 1.1 GB; inside one shared
allowance every night read invalid on the generator rather than on the server. The leg gives the
harness and the technicians a slice each
([`perf-shapes.yml`](../../.github/workflows/perf-shapes.yml), the `breakpoint`
entry), and the harness judges the technicians' slice by its own ceilings, so
either running short invalidates the night. A visit times the first page of one
site's device list, the page a technician's grid opens on, and keeps none of its
body; the `device_list` limits time that page. k6 and Gatling both treat a nearly saturated generator
as a failed run and add generator capacity; a larger shared allowance without a
measurement was not taken. The other legs keep one allowance shared.

**A generator that fell behind voids its phase; a server that took arrivals slower
is a reading.** Each phase records the share of its dials the machine generator
began more than 0.1 s past their turn. Each machine waits until its turn and never for
a length of time counted from when its task first ran, as k6 and wrk2 time their sends,
so a pause while a batch is asked for delays the dials due during it and none after
([`quic_fleet.go`](../../server/tests/loadtest/quic_fleet.go)). Past 1% the phase followed the generator's
schedule and the run is thrown out, in every profile and on every rung, the rungs
past a breaking point included, since a late generator would set that answer
([`validity.go`](../../server/tests/loadtest/validity.go)). The share of offered
arrivals that arrived is recorded beside it and judges nothing on its own: a server
98% busy that admits a wave slowly is what a spike exists to report, and a floor on
that share once discarded such a night as "the load was never offered" (78% against
80%). k6 draws the same line, counting the iterations it could not start on time as
dropped, apart from slow answers. Over the five nights of 2026-11-01 to 11-05 no
phase of any profile passed 0.35% late. For the phase the technician generator
times, the share of the technician arrivals it offered that completed and their
95th-percentile time are recorded and watched
([`loadtest-bundle-merge.sh`](../../scripts/loadtest-bundle-merge.sh)).

**A measured phase counts its wave to the finish.** The machines a measured phase
asks for are its wave. The phase holds still at its end until each has come online
or given up, for at most the 30 s a machine has to connect and register, so a
machine dialled in the phase's last seconds is counted when it finishes and the
next phase's wind-down cancels none of them
([`sequence.go`](../../server/tests/loadtest/sequence.go)). The bundle records the
share of the wave that came online and the 95th percentile of each machine's time
from its dial, certificate in hand, to online; enrolment stays outside that time,
since a machine returning after a power cut is already enrolled. The spike's fleet
is installed before its walk for the same reason, as the burst's is: 1,500 machines
enrolling in the wave hold the database at its processor limit, and technicians'
device lists wait 2 s at the median behind them where an installed fleet's take
3 ms. The spike holds
both: every machine of the wave online, and 95% of them within 5 s
([`spike.yaml`](../../load/profiles/spike.yaml)). No remote-management product
publishes such a number: NinjaOne, Datto, ConnectWise, MeshCentral and Netdata
show a machine connected or not, over a heartbeat of a minute or more, and spread a
returning fleet with randomised reconnects, as this agent's 0–30 s full jitter
does. The limit sits on a percentile because the single slowest machine is noise,
and the slow tail is what the SRE book names as the danger in a wave: a server that
answers after its client gave up wastes the work and draws a retry. Before the limit
the admission time's 95th percentile read 0.7 s on EPYC 9V45, 4.8 s on 9V74, 7.5 s
on Xeon 8573C and 22–27 s on EPYC 7763, with no machine lost.

**The bottom scaling rung's loss on 2026-10-22 was enrolment's.** Measured on one
runner, the 0.25-processor rung lost 24 machines (cut off when the walk ended, or
enrolments that gave up) on the server before enrolment wrote a certificate record,
151 on the server after it with one generator allowance shared, 69 shared and 61
with one allowance each, the last two on another runner. The record cost 127, the
shared allowance 8, so the generators keep sharing one allowance and enrolment's
free-number checks and its record became one insert inside the scoped transaction
the device lookup already opens: 0.74 to 0.45 ms of server processor time per
enrolment ([ADR-128](ADR-128-machine-identity-lifecycle.md)).

**Each step sits below what the rest of the stack leaves free**, so a step is a
question about the target and not about the node.

**The legs are read together.** An aggregation job downloads every leg and reads
the curve. It does not refuse a curve that fails to rise — one night is one
sample per step, and a sweep is for seeing a shape, not for gating on it. Each
sweep has one: `perf-scaling-curve.sh` over the processor rungs, and
`perf-volume-curve.sh` over the estates.

**A sweep offers the technician load it varies things against.** Whichever
variable a family holds constant has to be something the variable can move, and
machines arriving is not: the cost of a machine arriving barely changes with the
size of the estate already in the database, or with the second processor. So a
sweep leg runs a browser-side generator from its own profile beside the fleet,
folds what it timed into its bundle, and its curve refuses a leg that carries no
technician reading — a leg without one varied its variable against nothing that
could feel it, which is how a scaling curve came to be flat from one processor
upwards while every leg looked fine.

Both of the profile's technician numbers, because both are declared and they are
different loads: a rate of journeys is screens opened, and `sessions` is a count
held open. What each sweep publishes is a capacity claim — how many machines a
processor holds, what an estate of a given size costs — and a technician remoted
into a machine is the expensive thing the product does, so a ceiling read with
nobody watching a screen is a ceiling for a load that never happens. The harness
answers each session's machine side on these venues for the same reason it does
on the endurance one.

**An endurance run offers the operation whose cost it is measuring.** The leak
that family exists for stranded two goroutines on a relay session that had
*finished*, and the family churned machines rather than sessions: its profile
declared one to three sessions held open through every phase and nothing on the
venue offered any, so five hours walked the arrival path thousands of times and
the path the defect sat on not once. The browser-side generator the sweep legs
run offers both of that profile's technician numbers there too, and the harness
answers each session's machine side — which is also what puts the sessions into
the denominator the conservation reading divides by, taking it from a few
thousand machine-lives to those plus tens of thousands of finished sessions. The
leg re-earns its own limits in the same change, by the rule above.

**A ladder declares what counts as failing**, and the run reports the last step
that held, the step that failed, and the reading that decided — plus how many steps it
read, because "nothing gave out" is a different answer from "nothing was tried".
It also reports what ran out: every resource reading the two steps both took —
the target's processor, the generator's room, each end's dropped datagrams — set
side by side where it moved, so the answer names a resource and not only a line
that was crossed.

**The volume family's estate is the machines enrolled.** Its legs hold the
technician load constant and differ in how many machines are enrolled and
connected, because a fixture's name does not decide how much data exists and the
fleet a leg enrols does. What an estate accumulates over months — inventory, the
audit trail, telemetry history — and whether removing it leaves dead rows or
cleanup work behind are outside it: a leg lives for minutes, so none of that is
in it to measure, and weighing stored history would be a family of its own
rather than a larger leg of this one. What each leg does weigh is the database's
size and the series its fleet occupies in the metrics store, each against the
empty stack.

**The profile offers the load and names the window.** The profile's own shape is
projected into the generator, journeys arrive at a rate rather than all at once, and the
percentile is taken over the phase the profile marks rather than over the whole
run including its ramp.

## Consequences

Changing a limit is a change to one file, visible in a diff, in the same place
as the measurement it governs.
