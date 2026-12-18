# Non-Functional Testing

- [Load and soak tests](#load-and-soak-tests)
  - [Profiles and evidence](#profiles-and-evidence)
  - [The seven families](#the-seven-families)
    - [Finding what leaked](#finding-what-leaked)
    - [Opening a soak dump](#opening-a-soak-dump)
  - [k6 scenarios](#k6-scenarios)
    - [Load comes from the profile](#load-comes-from-the-profile)
    - [One address per technician](#one-address-per-technician)
  - [QUIC harness](#quic-harness)
  - [The catch-up leg](#the-catch-up-leg)
  - [The burst leg](#the-burst-leg)
  - [In CI](#in-ci)
- [Leak checks](#leak-checks)
- [Speed checks](#speed-checks)
  - [Benchmarks](#benchmarks)
    - [Running them locally](#running-them-locally)
    - [Regressions](#regressions)
  - [Bundle size](#bundle-size)
  - [Lighthouse](#lighthouse)
- [Fuzzing](#fuzzing)

How the system behaves under load, over a night, against a clock and given
input it was never meant to receive. Whether it gives the right answer is
[Testing](./Testing.md); whether it survives its own parts failing is
[Fault Injection](./Fault-Injection.md).

## Load and soak tests

A run is valid, failed, or **invalid**. Valid and failed are both measurements —
one of a system that held, one of a system that did not — and both belong in the
trend. Invalid is the third: the run did not measure the system, because a
scenario produced no rows, the generator ran out of room, or a safety ceiling
stopped it. An invalid run never enters the trend, because a partial night
absorbed as data lowers the window median and the next genuinely slow night then
compares favourably against it and passes.
[ADR-082](../adr/ADR-082-load-run-validity.md) is
the decision behind that and everything below it.

### Profiles and evidence

A run reads one profile and writes one evidence bundle.

**Profiles** live in [`load/profiles/`](../../load/profiles) and are versioned.
Each declares its family, the environment class it runs in, the fixture it needs,
an ordered phase list, the safety limits that stop it, and the numbers its
results are read against.

Those numbers live in the profile and nowhere else, which
[ADR-101](../adr/ADR-101-load-profiles-and-limits.md) settles. A
measurement carries at most one limit that fails a night, per direction, and any
number of marks that only report — a floor under a collapse and a target
somebody is watching before enforcing are different statements, and a profile
that collapsed them would lose whichever it dropped. Every measurement the
extraction produces is either limited or named in the profile's `ungated:` list
with a stated reason, because the limits the profile took over had a catch-all
and a list without one can lose protection while looking like consolidation.
[`loadtest-gate-check.sh`](../../scripts/loadtest-gate-check.sh) reads them in
the publish step, where the browser-side and machine-side rows have been joined;
[`loadtest-regression-check.sh`](../../scripts/loadtest-regression-check.sh)
keeps the fortnight comparison and holds no numbers of its own. The environment vocabulary has no production member, which is
what makes "production is never a target" a property of the schema rather than of
a reviewer's attention.

The environment also decides which safety limits mean anything. The processor
ceiling is a promise made to whatever else sits on the node, so a staging profile
declares one and a disposable runner stack — created by the job and thrown away
with it — may not: driving the processor is the scaling sweep's whole experiment,
and a ceiling nothing consults reads as protection that is not there. The memory
and disk ceilings hold everywhere, because past them the node has nowhere to put
what the run produces. The schema enforces both halves.

The venue also decides *how* the machine is read, which
[ADR-107](../adr/ADR-107-where-a-run-happens.md) settles.
A run that owns its box is read at the instant it looks, because the minute
before that look is the job's own image build. A run that is a guest on a cluster
node reads the processor's busy share across the whole node, from two readings
of the kernel's processor counters — ten seconds apart before the walk, and since
the last reading after that, at least a second apart: the kernel counts
processor time in ticks, and two readings taken back to back can find no time
passed. A load average counts tasks waiting on more than the
processor, and on one night it read a node 20–24% busy as 89% committed. Which of
the two a run is comes from whether the kernel gives it a processor allowance of
its own, the same question that decides whose room the generator's reading
describes.

A guest that finds the node past its ceiling before the walk waits for room
rather than refusing at once ([`room_wait.go`](../../server/tests/loadtest/room_wait.go)):
it reads again after a wait that starts at 15 seconds and doubles to at most five
minutes, each a random time between half and all of its step so the readings
never lock onto a busy spell that repeats on a clock, and walks at the first
reading under the ceiling. Past `LOADTEST_ROOM_WAIT_SECONDS`
([`loadtest-run-budget.sh`](../../scripts/loadtest-run-budget.sh)) it stops, and
the night is recorded as **not started** with the readings it took, kept out of
the trend, and quoted in the alert. The staging claim's quiet period for the
shared server's alerts opens only once the harness has found room, so a server
busy for a reason of its own still alerts while the run waits.

**Bundles** are versioned JSON, one per run, uploaded as a workflow artifact. A
bundle carries what produced the numbers, on what hardware, against how much
data, what load was offered, what load arrived, what the run observed, and what
state it left the system in. The metrics store retains 30 days, so the bundle is
authoritative and the dashboard is a view of it; a bundle missing a mandatory
section fails the run rather than entering the trend as a thinner version of a
real one.

Every field in it is a reading or is absent, which is what
[ADR-082](../adr/ADR-082-load-run-validity.md) settles
and what the validation enforces. Both sides of the measurement are recorded
because a latency figure is a property of the pair: the target's own limits are
handed in by whoever started it — the sweep's matrix value, or the cluster's own
container spec through
[`k8s-quantity.sh`](../../scripts/k8s-quantity.sh) — and the generator reads
itself, including how much room it had left. A generator nobody measured
invalidates the run.

That room is bracketed around the load rather than sampled after it, and it names
whose room it is. A generator with an allowance of its own — a cgroup quota, on its
own cgroup as the staging load-test pod has, or on the slice above it that the
runner's generators share — is measured against that allowance, and three
rules fall on the figure: too little processor left, too much memory held, or too
much of the run spent runnable and refused the processor. The breakpoint and
catch-up legs give the technicians a slice of their own, named to the harness
(`-technician-cgroup`), which judges it by the same three rules. A generator that shares
a box with the system it measures, which is what the throwaway stack is, has no
allowance to be measured against; its figure is carried as evidence and the
question of whether it offered the load is answered by its own lateness, which is
a reading of the fleet.

The arrival rate is two pairs, not one, because two processes offer arrivals. The
machine side is the harness's own and is measured from the fleet; the technician
side is the profile's declaration, which the browser-side generator times. Beside
the machine side sits the harness's own lateness: the share of the phase's dials it
began more than 100 ms past their turn. Past 1% the phase followed the generator's
schedule and the run is thrown out; below it, arrivals slower than offered are the
server's answer, and the arrival share judges nothing on its own. A measured phase
also counts its wave to the finish: it holds still at its end, for at most the 30 s a
machine has to connect and the five minutes its sign-in has to be answered, until each
machine it asked for has come online or given up, and records the share that came online and the 95th percentile of their
times from dial to online, which a profile can hold to a limit. A phase's latency is
a live round trip taken
during the phase — a machine that connects, handshakes, registers and hangs up —
because the control stream has no reply to a heartbeat.

Beside a phase's wait times sits how hard the target worked over that phase: its
own processor counter, read off the same page the harness reads registration
timing and goroutine counts from, bracketed around the phase and divided by the
phase's clock and by the processor allowance the target was declared with. What
it states is *the target used this share of what it was given*, which compares
across a rung with half a processor and a rung with four. Without it, a target
that has run out of processor and one that is idle but slow produce the same
wait times, and those are different problems with different fixes. A run that
read the target's own account of itself is held to producing the figure for
every phase, because both come off the one page.

A phase is also an offer, and the fleet is what makes the offer true. A step
going from eight thousand machines to sixteen thousand over five minutes is
offering fifty-three arrivals a second, so the fleet spreads the machines it is
adding across the window it has to add them in rather than dialling them all at
once. The server refuses enrolments past about a hundred a second on purpose, and
a burst past that is turned away and counted as machines that could not arrive —
which reads as a system that could not absorb the load rather than as load that
was never offered. [ADR-082](../adr/ADR-082-load-run-validity.md)
is the decision.

A machine that arrived and a machine that ended cleanly are two facts, and every
count in a bundle says which one it is. The fleet that exists is the machines
that reached registered; a severance is recorded beside that and never inside
it. A summary counting the survivors reported a fleet of 439 in a run that had
filed 10,520 machines under a customer, and took the connect, handshake and
registration series from those 439 alone — which drops the slowest arrivals
first, so a run reads faster the more of its fleet it loses. On a system that
holds the two counts are the same number, which is why only a night that severed
its fleet can tell them apart.

A phase that winds down offers nothing, and that decides what its error rate is
a reading of. An outcome is known when a machine's life ends rather than when it
began, so a dial that started under the level before this one can end under this
one, and a phase reaching for nobody has the tail of the phase before it as
every outcome in its window. The error ceiling therefore falls on a phase that
offered arrivals, and so does a sign-in limit: the profile check refuses one on a
phase that holds or sheds machines. Where the question is whether a crushed
system came back, the phase asking it offers them: the generator never replaces a
machine it lost — the gap between the level asked for and the level connected is
the finding — so the ladder empties its fleet and dials the opening load again
rather than holding what the top rung left of it. That recovery is the ladder's
measured phase, so its technicians and its levels say whether the system came back.
The technicians leave the overload with the machines: the harness says when its
ladder gives, and k6 stops there and starts again for the phases the harness still
walks, its first run's summary kept beside the bundle as `<scenario>-ladder.json`
([`safety.go`](../../server/tests/loadtest/safety.go),
[`loadtest-k6-alongside.sh`](../../scripts/loadtest-k6-alongside.sh)).

The breakpoint family carries one thing the others do not: what counts as giving
out. `gave_out` names an error rate, a wait time, or a share of the target's
processor allowance, and the run reports the last rung that stayed inside all of
them, the first that did not, and the reading that decided it — together with how
many rungs it looked at, so "nothing gave out" cannot be reported by a ladder
that walked nothing. Without a declared definition the family's answer is
whatever the run happened to survive
([ADR-101](../adr/ADR-101-load-profiles-and-limits.md)). A rung that held keeps
the ordinary promises up to the fleet its venue is recorded holding
([`loadtest-venue-ceilings.sh`](../../scripts/lib/loadtest-venue-ceilings.sh));
a rung that held past that fleet is reported against the same marks.

Two of a bundle's readings are taken by steps outside the harness: the fleet's
weight on disk, read from the database once the fleet exists, and the technician
journeys, timed in another pod.
[`loadtest-bundle-merge.sh`](../../scripts/loadtest-bundle-merge.sh) folds those
into the bundle and fails when there is nothing to fold.

It folds one more thing from the same export: how many of the run's requests the
server refused at the door, beside how many it made. The server counts requests
per address, so a night whose presented addresses were not believed spends one
allowance between every virtual user — it fills with refusals, reds the
error-rate gate, and is shaped exactly like a night against a slow server. The
count is what tells a broken test setup from a finding about the product. It is
not free in the export: what k6 publishes about failures is a single pass/fail
rate with no breakdown by status, so the scenarios count it themselves, through
the one request client they all share, and a nought is recorded on every answered
request so a clean night's series exists rather than being absent. The merge
refuses an export that made requests and carries no count of them, and
[`perf-bundle-verdict.sh`](../../scripts/perf-bundle-verdict.sh) prints the share
beside the verdict — with a note, not a gate, past one per cent
([ADR-116](../adr/ADR-116-forwarded-addresses.md)).

Both schemas, their validation and the verdict rules live in
[`server/tests/loadtest/`](../../server/tests/loadtest) and are exercised by the
nightly legs that run them.

### The seven families

| Family | Venue | Driven by | Why there |
|---|---|---|---|
| [Normal](../../load/profiles/normal.yaml) | Staging, nightly | [`load-test.yml`](../../.github/workflows/load-test.yml) | the everyday shape on the hardware production runs on, against a server reserving and capped at exactly what production is |
| [Peak](../../load/profiles/peak.yaml) | GitHub-hosted runner, nightly | [`perf-shapes.yml`](../../.github/workflows/perf-shapes.yml) | the busiest ordinary morning is two thousand machines, and the cluster node has 150 millicores left to reserve |
| [Spike](../../load/profiles/spike.yaml) | GitHub-hosted runner, nightly | [`perf-shapes.yml`](../../.github/workflows/perf-shapes.yml) | a site whose link came back is the same two thousand, installed before the walk and arriving at once |
| [Burst](../../load/profiles/burst.yaml) | GitHub's ARM runner, nightly | [`perf-shapes.yml`](../../.github/workflows/perf-shapes.yml) | the spike's two burst cases at production's size and limits, on production's processor family |
| [Breakpoint](../../load/profiles/breakpoint.yaml) | GitHub-hosted runner, nightly | [`perf-shapes.yml`](../../.github/workflows/perf-shapes.yml) | a capacity test that stops short of the capacity measures nothing, and saturating the cluster node throttles production's own probes |
| [Volume 500](../../load/profiles/volume-500.yaml) | GitHub-hosted runner, nightly | [`perf-volume.yml`](../../.github/workflows/perf-volume.yml) | staging's database shares the node root with production; a runner brings its own disk |
| [Volume 2,000](../../load/profiles/volume-2000.yaml) | GitHub-hosted runner, nightly | [`perf-volume.yml`](../../.github/workflows/perf-volume.yml) | the middle point of the sweep: the legs differ in machines enrolled, because the fixture names do not differ in how much data they hold |
| [Volume 8,000](../../load/profiles/volume-8000.yaml) | GitHub-hosted runner, nightly | [`perf-volume.yml`](../../.github/workflows/perf-volume.yml) | the far point, four times the largest fixture any name plans |
| [Scaling](../../load/profiles/scaling.yaml) | GitHub-hosted runner, nightly | [`perf-scaling.yml`](../../.github/workflows/perf-scaling.yml) | the sweep needs four or five processor points and the cluster offers one |
| [Catch-up](../../load/profiles/catch-up.yaml) | GitHub's ARM runner, nightly | [`perf-catchup.yml`](../../.github/workflows/perf-catchup.yml) | a spike of its own: the whole fleet back after an hour away, at production's limits on production's processor family, which the cluster node has no room to host beside production |
| [Soak](../../load/profiles/soak.yaml) | GitHub-hosted runner, weekly | [`soak.yml`](../../.github/workflows/soak.yml) | the run owns the machine and destroys it, which is what makes following a held object with a debugger possible at all |

Every row names a workflow that runs it, and
[`scripts/tests/loadtest-family-venue.test.sh`](../../scripts/tests/loadtest-family-venue.test.sh)
holds the table to that in both directions: a profile no workflow names is a
family this page would otherwise describe in the present tense while it never
ran, which the live-state gate structurally cannot see — it looks for past-state
narration, and this is a present-tense claim about something that does not
happen.

Both sweeps are read back, each by a job of its own that downloads every leg and
publishes the curve —
[`perf-scaling-curve.sh`](../../scripts/perf-scaling-curve.sh) over the processor
rungs and [`perf-volume-curve.sh`](../../scripts/perf-volume-curve.sh) over the
estates. Each refuses a sweep that could not measure at all: a leg that measured
nothing, legs holding the same point, fewer legs than a curve needs, or legs that
all came back saying the same thing. Neither refuses a curve that fails to rise,
because one night is one sample per leg and two nights from the same code have
disagreed about the shape.

Each leg also runs a browser-side generator from its own profile beside the
fleet, folds what it timed into its bundle, and its curve refuses a leg that
carries no technician reading. Whatever a family holds constant has to be
something its variable can move, and machines arriving is not: that cost barely
changes with the second processor or with the size of the estate already in the
database, which is how a scaling curve came to be flat from one processor upwards
while every leg looked fine.

Both halves of the profile's technician load, because both are declared and they
are different loads: a rate of journeys is screens opened, and `sessions` is a
count held open. What each sweep publishes is a capacity claim — how many
machines a processor holds, what an estate of a given size costs — and a
technician remoted into a machine is the expensive thing the product does, so a
figure read with nobody watching a screen describes a load that never happens.
The harness answers each session's machine side on these venues for the same
reason it does on the endurance one, and
[`perf-stack.test.sh`](../../scripts/tests/perf-stack.test.sh) holds each family
to offering what its own profiles declare and to folding what it offers, in both
directions. The breakpoint ladder offers each rung's declared sessions too, and
its bundle sets the sessions opened beside the sessions declared.
[ADR-101](../adr/ADR-101-load-profiles-and-limits.md) is
the decision behind all of that, and behind the two things that made the sweeps
readable in the first place: the rungs sit below what the rest of the stack
leaves, so the generator's share no longer shrinks as the server's grows, and the
fleet sits where the rungs can differ at all.

How large a fleet a profile may ask for is a property of its venue, and the
figure is a reading rather than a target:
[`loadtest-venue-ceilings.sh`](../../scripts/lib/loadtest-venue-ceilings.sh)
carries one row per venue with the run that established it, and
[`loadtest-venue-ceiling.test.sh`](../../scripts/tests/loadtest-venue-ceiling.test.sh)
refuses a profile asking past its row. A capacity ladder is the one shape allowed
through, and it identifies itself by declaring `gave_out:`; in exchange it owes a
rung at or below the ceiling and one above, or nothing in it can be named as the
last that held. See [ADR-107](../adr/ADR-107-where-a-run-happens.md).

On the sweep legs the generators run inside a declared processor and memory
allowance of their own
([`loadtest-generator-share.sh`](../../scripts/loadtest-generator-share.sh)) — the
machine harness and the browser-side k6 in one shared slice — so the stack's
consumers are declarations rather than a remainder. A machine that cannot grant one says so and the run goes ahead
unbounded, and the bundle's headroom scope is what says which of the two
happened. The endurance run takes the remainder instead: its stack's three
services declare well under half the runner's processors between them and the
load offered beside its fleet is small, so what is left over is far more than
the harness asks for — and the bundle's headroom is the reading that would say
otherwise rather than an assumption that it cannot happen.

A runner is x86_64 and production is ARM64, so every family but the first
produces comparisons — between fixture sizes, between processor counts, between
one night and the next — and never an absolute capacity claim about production
hardware. Staging is the one venue on the hardware production actually runs on,
which is what its row is for. The runner families' stack is
[`deploy/docker-compose.perf.yml`](../../deploy/docker-compose.perf.yml), and the
volume family also weighs the fixture it built with
[`scripts/perf-weigh-fixture.sh`](../../scripts/perf-weigh-fixture.sh): the
database's size and the series the fleet occupies in the stack's metrics store,
each against the empty stack. The harness's own reader and the merge are both
tested against a weighing that script wrote on the stack, held to the script's
current shape.

On every runner leg the machine-facing path is production's
([`perf-stack-quic.sh`](../../scripts/perf-stack-quic.sh)): the runner is given
the receive-buffer ceilings production's node has before the stack starts, and
the generator dials the name on the server's certificate, mapped to the
container's own address, rather than the published port Docker relays. A run
either end of which still got less receive buffer than the transport asked for
fails. Each phase carries the generator's own room over that phase and the
datagrams each end's kernel dropped, and a ladder's breaking point sets the rung
that held beside the rung that gave for every one of those that moved.

The endurance run is five hours with the fleet coming and going rather than
eight holding still. Holding a connection is not work: an unchanging fleet
finishes one operation per machine for the whole run, which leaves a leak
detector almost nothing to divide by, and five hours also fits inside the six a
scheduled job is killed at. Its ten cycles end and restart 250 machines each.

It offers the technician load its profile declares alongside that, from the same
browser-side generator the sweep legs run: a rate of journeys, and one to three
sessions held open through every phase. The sessions are the point of it. The
leak this family was written for stranded two goroutines on a session that had
*finished*, so a run opening none never performs the operation it exists to
watch — and they count twice over, because the harness answers each session's
machine side and those answers join the machine-lives in the denominator the
conservation reading divides by. Both generators' numbers are folded into the
run's own evidence bundle beside the machine side.

#### Finding what leaked

The conservation reading says whether a completed operation gave back what it
took. It does not say where, and the distance between those two answers is a
week: the run that produced the evidence is over, the machine is destroyed, and
the next endurance run is seven days away. Two readings close it, and they answer
different halves.

**What grew.** The soak takes the target's goroutine and heap profiles on an
interval and keeps every one beside the bundle, in the symbolised text form —
because the binary that would resolve a protocol buffer's addresses does not
outlive the job. The bundle's `leak_trail` reports the difference between the
readings as growth at a named line, ranked heaviest first, with the number of
intervals each stack grew in beside it: a leak grows in nearly every interval,
a cache that filled once grows in one. For a stuck-goroutine leak that is the
whole finding — the profile carries a count and the stack it is parked on.
A profile the target would not answer with is counted rather than skipped, and
a trail of fewer than two readings fails validation, because a single reading
cannot have found that nothing grew.
[ADR-119](../adr/ADR-119-finding-a-leak.md) is the decision.

**What holds it.** A heap profile records where an object was born, and a leak is
about what is still pointing at it. So
[`loadtest-reference-walk.sh`](../../scripts/loadtest-reference-walk.sh) takes a
core off the running server without stopping it and walks the heaviest live types
back to the root that keeps them alive — a global, or a named variable in a live
goroutine's frame. It runs here and nowhere else: it needs to attach to a process
and it needs a binary that still carries its debugging information, and this is
the venue where the run owns the machine and destroys it. Every way the walk
cannot happen is a refusal rather than an empty report from
[`loadtest-reference-walk.sh`](../../scripts/loadtest-reference-walk.sh). The core is compressed and encrypted before the walk reads it, the
plain copy is removed on every exit, and the encrypted file is uploaded as the
`soak-dump` artifact beside the plain `soak-bundle` that carries the reports.
[ADR-119](../adr/ADR-119-finding-a-leak.md)
is the decision, including why this target is built with its symbol table kept
and why the dump is encrypted to a key no workflow holds.

#### Opening a soak dump

The dump is encrypted to the maintainer's own `age` key, whose private half is
on the maintainer's machine and nowhere else. `age` and `zstd` are installed at
the versions [`tool-versions.sh`](../../scripts/lib/tool-versions.sh) pins by
[`install-dump-tools.sh`](../../scripts/install-dump-tools.sh); the reader is
built by [`install-viewcore.sh`](../../scripts/install-viewcore.sh). Download the
`soak-dump` artifact of the run, then:

```bash
age -d -i ~/.config/age/opengate-soak-dump.key core.<pid>.zst.age | zstd -d -o core.<pid>
```

and read it with the program copy from the same run's `soak-bundle`.

### k6 scenarios

Three k6 scenarios in [`load/k6/scenarios/`](../../load/k6/scenarios), each
building its executors from the profile the night walks:

| Scenario | Exercises |
|----------|-----------|
| [`api-baseline.js`](../../load/k6/scenarios/api-baseline.js) | A technician's round: health, current user, sites and the device list, then one machine's page and one instruction sent to it, each timed on its own |
| [`relay-throughput.js`](../../load/k6/scenarios/relay-throughput.js) | A real remote session: the operator's side of the relay, timing its own frame coming back from the machine. Each held session takes a machine of its own, since a machine takes one session at a time, and the setup refuses a fleet smaller than the sessions the profile holds |
| [`concurrent-agents.js`](../../load/k6/scenarios/concurrent-agents.js) | Agent-shaped device and session reads spread across the fleet's sites |

`setup()` takes throwaway members of the staging organization through
[`load/k6/lib/session.js`](../../load/k6/lib/session.js) — one account per
simulated technician, from a pool sized so no account passes its own request
allowance — and reads the sites they can see. Beside a walk on a runner the
accounts are signed in before the walk starts, since each sign-up has the server
check a password and a returning fleet leaves it no processor for that: the
harness says when its administrator exists, a sign-in step
([`sign-in.js`](../../load/k6/sign-in.js)) signs every scenario's accounts in and
writes them to a file each scenario reads, and the walk waits for that step's
word for at most ten minutes
([`loadtest-k6-alongside.sh`](../../scripts/loadtest-k6-alongside.sh),
[`technicians_ready.go`](../../server/tests/loadtest/technicians_ready.go)). The
staging run registers its members in `setup()` itself. Where a scenario times a journey against one machine, it reads
the fleet once, in `setup()`, from a site chosen for holding machines, and keeps up to a hundred of their
ids; each visit still asks for the whole list and times it, keeping none of its body, so the generator's
memory follows its visits rather than the fleet
([`loadtest-k6-bodies.test.sh`](../../scripts/tests/loadtest-k6-bodies.test.sh)): an estate spreads its fleet
over its sites, so a site picked for sorting first is empty as often as not, and
a journey with nothing to open publishes a zero indistinguishable from a fast
night. The scenarios act on the fleet the estate already holds rather than
standing up their own: organization is the visibility boundary, so a member
reads the whole fleet, while creating a site is administrator work the server
refuses, and a scenario that built its own fixtures would measure the 403 path
instead. What they do send a machine is idempotent and stops at the server
accepting it, so a run times the acceptance path without a fleet-wide side
effect. `setup()` throws on an unexpected status, so a broken precondition names
itself rather than turning every request in the run red.

#### Load comes from the profile

How many journeys a second arrive and how many sessions are open are
technician-side numbers, and the profile is where both are written down
([ADR-101](../adr/ADR-101-load-profiles-and-limits.md)). The projection
in [`scripts/lib/loadtest-profile.sh`](../../scripts/lib/loadtest-profile.sh)
hands the walk to the generator, which turns each phase into one arrival-rate
scenario tagged with that phase's name.

Arrival rate rather than a fixed count of virtual users: a fixed count is a
closed loop, where each user waits for its own reply before asking again, so a
server that has slowed is offered *less* work and the latency it reports
understates the damage. What the open loop costs is a second way to be wrong —
a generator that cannot keep the rate offers less and the night reports a
healthy system nobody finished asking — so `dropped_iterations` is a number the
profiles hold to a limit.

Tagging by phase is also what lets a percentile be taken over the load rather
than over the climb to it. A profile marks one phase `measured: true`, and the
generator names that phase's sub-metric in a mark that cannot fail
(`exportOnly` in [`profile.js`](../../load/k6/lib/profile.js)) — k6 exports a
tagged sub-metric only when a mark names it — and both the canonical row and the
bundle read that sub-metric where it exists. The scripts hold no other mark and
no number: every limit lives in the profile. A generator joins the
walk where the walk is, from the start time the harness announces — one that
started the shape again from its beginning would hold its steady window open
past the drain.

#### One address per technician

The server counts a signed-in request under its account and any other under its
address, at about a hundred a second
([API router](../../server/internal/api/api.go)). A run driving the server from
one pod under one account and one address would spend one allowance between all
of it, making the rate limiter the run's throughput: the latency figures would
describe an idle system and no throughput regression could show.

Each simulated technician signs in to an account of its own and presents an
address of its own, and so does each arriving machine — from 198.18.0.0/15, which
RFC 2544 reserves for benchmark traffic, so a synthetic address can never be
somebody real. The limit is still enforced at full strength; the budget is
simply per technician.

A presented address is believed only from a peer the deployment has named as a
proxy, which is narrower than the rule it replaced — see
[ADR-116](../adr/ADR-116-forwarded-addresses.md)
and [Security](Security-and-Dependencies.md#rate-limiting).
[`scripts/tests/loadtest-rate-budget.test.sh`](../../scripts/tests/loadtest-rate-budget.test.sh)
sizes one technician's own share against the router's limit and holds the whole
chain that makes the address believed — the label the pods carry, the service
that selects it, the trusted list that names the service — because a single
broken link puts every technician back behind one allowance and the night
reports it as the server failing.

Every name a run creates carries the run's marker and its own seed, so two nights
never ask the server for the same customer.
[`scripts/loadtest-cleanup.sh`](../../scripts/loadtest-cleanup.sh) removes what
matches — accounts, customers, sites and machines — and counts each kind, and
[`loadtest-bundle-merge.sh`](../../scripts/loadtest-bundle-merge.sh) folds that
count into the bundle after the run, residue and all: a run that says it left
nothing has to have looked, and a kind that is removed but never counted is a
kind whose residue nobody can see. The harness writes its bundle before anything
is removed, so its own cleanup section is uncounted and says why; on the
disposable stack nothing outlives the job and the bundle says that rather than
counting nought. The statements are held to the live schema by a test in
[`server/tests/loadtest/`](../../server/tests/loadtest) that runs the script
against a database the migrations built, so a column that moves fails the day it
moves rather than the next night.

The relay scenario needs a machine on the other end of every session it opens, so
the QUIC harness holds its fleet connected for the whole k6 window rather than
running after it. What the metric records is the operator's own frame going out
through the server, through the machine, and back. The relay is a byte pipe —
the agent protocol is MessagePack, so the server forwards every frame as binary
— and k6 delivers a binary frame to a different handler than a text one, so the
operator's side listens on both. Listening on one leaves the echo arriving at a
handler that does not exist: the frame lands and is counted, the round trip is
never recorded, and each iteration spends its whole echo timeout waiting for an
answer it already had.

Each scenario declares the workload it performs, and that name travels with every
sample into the trend store. A window baseline is only a baseline for the work
that produced it, so a scenario rewritten to measure something else takes a new
name and is compared against itself rather than against what it replaced. See
[ADR-038](../adr/ADR-038-ci-trend-store.md).

The scenarios spell their URLs by hand, so
[`scripts/tests/api-endpoint-drift.test.sh`](../../scripts/tests/api-endpoint-drift.test.sh)
checks every path and query parameter they send — and every one
[`deploy/scripts/smoke-test.sh`](../../deploy/scripts/smoke-test.sh) probes — against
[`api/openapi.yaml`](../../api/openapi.yaml), which is what makes a route rename fail
in the gauntlet rather than in the nightly.

[`scripts/loadtest-k6-run.sh`](../../scripts/loadtest-k6-run.sh) runs each scenario and
keeps its summary export only when the run produced a measurement. A script
exception does not, and its export is discarded so the handful of requests
`setup()` managed never enters the trend the regression check compares against.
A run stopped where a ladder gave keeps its export under the ladder's name, which
no trend reads.
k6's own failed-mark exit is an error that names the scenario: the scripts declare
no mark that can fail, so one firing means a script has grown a limit that
belongs in the profile.

Against staging, k6 itself runs in a short-lived cluster pod through
[`scripts/loadtest-k6-incluster.sh`](../../scripts/loadtest-k6-incluster.sh), which
executes the same k6 argument list beside the server and copies the summary export
back to the runner for the decision above. A start the node never received is made
again; a connection lost once k6 is running fails the scenario, since a second start
would put a second generator on the server. Generating load one hop from the server
is what keeps the trend a measurement of the server rather than of the path to it.
The generator pod holds its own processor and memory allocation, separate from the
server's: sharing them is why the API mark had to be set wider than any regression
worth finding.

### QUIC harness

[`server/tests/loadtest/`](../../server/tests/loadtest) connects N machines, each
performing the full mTLS QUIC handshake and registration, then holds them
connected and behaving — heartbeats and telemetry on a jittered cadence,
reconnects with a backlog to drain, duplicate connections, and the machine side
of any relay session the server hands it. It reports p50/p95/p99 for connect,
handshake and register, and writes an evidence bundle.

It also reports the window the fleet arrived in — from the run's start to the
moment the server answered the last machine's sign-in — and that is what the run's
arrival rate divides by. The run's own wall clock is nearly all hold: `-hold` keeps every
machine connected so the k6 relay scenario has something to open sessions
against, so a rate taken from it describes the hold rather than the arrival, and
a hundred machines that all arrived report a fraction of one per second.

A machine is online for the harness when the server's first answer to its sign-in
arrives, because the server writes to a machine only once it has taken it. The
harness times the sign-in from its send to that answer, so a wait inside the server
counts, and waits at most the five minutes the fleet-return promise gives every
machine; the fleet-online figures and the census read that moment, so the run never
counts a machine the server has not. The registration figure the run publishes is
still the server's own: `-metrics-url` points the harness at how long registration
took from the register frame to the device row, published where that row lands,
with the connection pool beside it, its scale reaching the same five minutes. A registration queued behind a connection and one executing slowly are
the same latency until the pool says which. That figure is the one the run
publishes: a run the server did not answer publishes no registration line at all,
because an absent figure is honest where a local write under registration's name
is not.

```bash
# 100 machines against a local stack, enrolled with a token minted for the run
cd server && go run ./tests/loadtest/ -agents=100 -addr=127.0.0.1:9090 \
  -enroll-url=http://127.0.0.1:8080 -enroll-token="$ENROLLMENT_TOKEN"

# Against staging: build the fleet through the API as the seeded service
# account, enrol the way an installer does, hold the fleet connected, and answer
# session requests so a generator can measure the relay
cd server && go run ./tests/loadtest/ \
  -agents=500 -addr=10.0.0.42:9090 \
  -enroll-url=http://opengate-staging-server:8080 \
  -metrics-url=http://opengate-staging-server:8081 \
  -fixture-account="$SERVICE_ACCOUNT" -fixture-password="$SERVICE_PASSWORD" \
  -relay-sessions -hold=8m \
  -profile=../load/profiles/normal.yaml -bundle=/tmp/loadtest-bundle
```

A run given a profile walks its phases — climbing to each declared level, holding
there, and winding down at the end — rather than offering the whole fleet at once
and waiting. The machine it shares is read between phases against the profile's
own limits, and a run that has pushed it past them stops there.

The fleet itself is built through the same interface a technician uses:
customers, sites and operator accounts are ordinary requests, and the machines
arrive by enrolling with a credential the run mints and spends. The profile names
the fleet to build, and `-fixture-seed` decides it, so the same seed reproduces the
same fleet exactly. `-fixture-split` builds a fleet of `-agents` machines instead,
divided evenly or lopsided between customers with a site per 50 machines, and
`-peak-agents` scales every phase so the highest holds that many.

The hand-started [`load-test.yml`](../../.github/workflows/load-test.yml) offers
both as choices: how many devices the steady phase holds, and how they divide
between customers. Only a run of the nightly's own 500 devices split evenly
publishes its readings into the nightly trend; any other run is judged by its
profile's limits on its own page.

Every machine enrols through the server, because the server admits only
certificates it issued ([ADR-128](../adr/ADR-128-machine-identity-lifecycle.md)):
the harness keeps its own private keys and sends signing requests, and takes each
machine's number from the certificate the server returns. The fixture mints one
token for each site, naming its customer and the site, and one naming the
customer alone for a customer with no site; each machine spends the token of the
site its position picks, so it lands there at its first sign-in, as a rollout
from a site's install command does, and the run sends no request to file it
([`fixture_build.go`](../../server/tests/loadtest/fixture_build.go)). The tokens
are deleted after the run. A machine whose first dial never
arrived dials once more, as a real agent retries, and the bundle reports the
retries; only a dial that fails again counts against the run's error limit.

Every address the harness dials goes through one allowlist — the configured
target and the relay URL that arrives inside a session request alike — so a field
on the wire cannot send a generator somewhere the run is forbidden to go.

A machine that takes a session asks the session helper what a direct-link attempt
asks — six address requests, from sockets of its own, retried on the schedule
RFC 8489 sets ([`helper_requests.go`](../../server/tests/loadtest/helper_requests.go))
— so the helper shares the agents' UDP port with the whole fleet's QUIC traffic,
as it does in production. The bundle carries what was asked, what was answered
and what the server's helper counted as dropped. Every machine of the harness
asks from one address, so the helper's per-address allowance can drop a busy
rung's requests. A request left unanswered passes only when that allowance
dropped every send of its schedule and the helper dropped nothing for another
reason. Any other unanswered request fails the night.
Sessions themselves stay on the relay: a direct session's bytes never cross the
server, so the relay-only case is the server's worst
([ADR-127](../adr/ADR-127-direct-link.md)).

A machine returning with history catches up as the agent does: it asks for a turn,
and asks again when no answer comes within a minute and a few seconds, each repeat
counted in the bundle; a connection that goes silent ends the wait without a repeat.
Each machine records why its catch-up ended — caught up, never granted a turn, told
to wait more often than it asks again and how many times, a connection that broke
after its turn, or the run ending — once however often it reconnects: a machine
that caught up on any connection counts as caught up, and one that never did is
counted by its last ending. The machines caught up the catch-up profile holds to its
fleet are those machines, so a machine that reconnected is never counted twice.

Against staging the harness is launched detached inside its own cluster pod
through [`scripts/loadtest-quic-incluster.sh`](../../scripts/loadtest-quic-incluster.sh),
so the fleet is held by the pod rather than by a stream reaching it from the
runner. The launch is a call that returns in a moment and every later question —
is it offering a fleet, what did it decide, what did it print — is a fresh call
that can be asked again. The start returns only once the harness has announced
its fleet, which is why a fleet that never came up is reported by the step that
launched it rather than by a scenario four minutes later; a launch the API server
never got to the kubelet is made again, and one that reached the pod never is,
because a second harness would build a second fixture over the first one's names.
See [ADR-082](../adr/ADR-082-load-run-validity.md).

[`scripts/loadtest-quic-run.sh`](../../scripts/loadtest-quic-run.sh) applies the
same keep-or-discard rule the k6 half has to what that read-back returns: a fleet
that half connected is a measurement and its error rate is the finding, while a
harness that could not start describes its own failure and its output is
discarded.

[`scripts/loadtest-run-completeness.sh`](../../scripts/loadtest-run-completeness.sh)
then names which scenarios produced rows and which did not, and returns the
verdict that decides whether the night enters the trend at all.

### The catch-up leg

[`perf-catchup.yml`](../../.github/workflows/perf-catchup.yml) runs its leg on GitHub's ARM
runner with the server and the metrics store at production's limits and the
store at production's settings
([`docker-compose.perf-catchup.yml`](../../deploy/docker-compose.perf-catchup.yml)),
while a background writer stands in for the scrape load production's store
carries. It reads, in order:

- **A quiet minute** — the store's share of its processor and memory under the
  background load alone.
- **The store probe** ([`storeprobe`](../../server/tests/storeprobe)) — fifteen
  minutes of catch-up written by one sender, then by two, in the shared writer's
  request shape and the server's own encoding, beside a live-shaped writer
  timing each of its requests, with the store's largest memory, whether it
  started again, and whether it stopped answering, since every read of its
  figures has a time limit.
- **The store's state** ([`perf-store-state.sh`](../../scripts/perf-store-state.sh))
  — its container's state in one line, and its last log lines when it stopped,
  was killed out of memory, or a probe wrote no reading, read before the fleet's
  store replaces it.
- **The fleet** ([`catch-up.yaml`](../../load/profiles/catch-up.yaml)) — a fresh
  store; every machine installed before the walk, a few at a time
  (`-enrol-first`): enrolled with its site's token and connected once, so the
  server writes its row in that site and the walk's dial is a return with the
  certificate it holds, as an installed agent's is; then the harness's machines returning all at once, as
  after a release restarts the server, with an hour's gap each
  (`-backfill-gap`) and sending a live window each minute (`-live-every`), each
  at the second of the minute its machine id names, while they drain, with the
  busy morning's technicians at work beside them: the profile's sessions and
  arrivals, the harness answering session requests (`-relay-sessions`) and k6
  driving the browser side. The harness reads each `LiveWindowStored` and
  re-send request as an agent does, and records when the last gap was stored and
  how each batch was answered. The live promise is read from the machines: each
  window carries the second it was due to leave, one the harness was late for goes
  in order with its own second, and a window counts on time when its
  `LiveWindowStored` comes back within 5 s of that second; a window whose answer
  never came while the machine listened is a miss
  ([`live_from_machine.go`](../../server/tests/loadtest/live_from_machine.go)). The
  bundle and the run's summary also keep that count for each phase, a window
  counted in the phase it was due in, so a burst night shows whether the misses
  fell in the return or among the inventories; the limit reads the total. The
  server's own receipt-to-acceptance figure
  ([`opengate_ingest_acceptance_seconds`](../architecture/Metrics-Reference.md#telemetry-ingest))
  is kept beside it in the bundle, since it starts counting only once a reading is
  read. A leg whose machines send no live windows of their own, every leg but
  catch-up and the burst, reads its live promise from that server figure
  ([`loadtest-bundle-rows.sh`](../../scripts/loadtest-bundle-rows.sh)).
- **The runner's processor** — a fixed minute of hashing and compression at a
  quarter processor ([`cpu-benchmark.sh`](../../scripts/cpu-benchmark.sh)),
  beside the processor model the runner reports, so a night on different
  hardware shows.

The fleet's gates in the profile fail the night: live readings stored within
5 seconds, every machine's hour filled within fifteen minutes of the fleet's
return, 95% of the returning fleet online within 3 minutes of the return's start
and every machine within 5, none refused, the server's sign-in rate, and the
busy morning's connection limits, read against the run's own rows by
[`perf-bundle-limits.sh`](../../scripts/perf-bundle-limits.sh). The harness times
a phase's fleet online only where a limit names it, once the walk ends, so a
machine that came online after the phase closed still counts; a machine's own
sign-in time in the wave is watched. The return offers the fleet faster than the
promised rate, since a rate shows only when more than it is offered, and the rate
is the sign-ins finished per second over the time any machine of the phase waited
between its first dial and the server's answer, so an idle stretch counts for
nothing ([`fleet_online.go`](../../server/tests/loadtest/fleet_online.go)). A
machine a full sign-in line tells to come back later dials again after the wait,
as an agent does, and the count of such answers is recorded beside the run's
figures. A machine whose dial the full line refused redials on the agent's backoff
until the run ends, and counts from the dial that got it in. The store
probe's marks sit in the same profile and read pass/over; the night fails only
when a probe did not run its fifteen minutes. Its rate and live timing reach the
Performance Stack Trends dashboard beside the fleet's figures. The probe's readings are written into the leg's uploaded
bundle directory the moment it ends, and folded into the bundle after the walk
whatever became of the server, so a server that dies in the fleet walk leaves
the go/no-go its reading. The probe and the runner's benchmark are published
whatever the fleet's verdict
([`perf-vm-push.sh`](../../scripts/perf-vm-push.sh)), since they read the store
and the runner; a fleet run that measured nothing keeps only its own figures
out.

### The burst leg

The shapes nightly runs a second spike leg on GitHub's ARM runner with the server
at production's limits ([`burst.yaml`](../../load/profiles/burst.yaml)), through the
same shared leg workflow as catch-up, with the fleet installed and filed before
the walk. It holds two cases. The real peak: the whole fleet returns at once while
technicians open a connected machine's log page at the return's steady rate
([`log-pages.js`](../../load/k6/scenarios/log-pages.js)), the return being the
phase the technicians' times are read over; every page is owed, and the slowest
page shown and the count shown are its limits, beside every machine online and
live readings within 5 s. The technicians opening log pages are administrators,
since only an administrator reads a machine's raw log: before the walk the
fixture's administrator adds each to the administrators' group and it signs in
again ([`session.js`](../../load/k6/lib/session.js)). The safety case: every machine
then has one package inventory padded to the server's message ceiling to send, as a
fleet-wide reinstall has every machine send its inventory, and sends it in turn as an
agent does: it asks, waits out each deferral, sends on the grant and sends again
when told to ([`inventory_turn.go`](../../server/tests/loadtest/inventory_turn.go));
the harness prints the turns granted, deferred and sent again, and how many machines'
last answer was stored. The inventories sent and the server's count of those it stored
([`opengate_inventory_reports_stored_total`](../architecture/Metrics-Reference.md#telemetry-ingest))
are read over the phase, which is the recovery the case is judged on, and no
machine may drop. The harness asks the server's count at a fixed interval through
the phase ([`inventoryWatchEvery`](../../server/tests/loadtest/inventory_burst.go))
and keeps the seconds until it first held one inventory for every machine
(`inventory_all_seconds`), so the night says how long the whole fleet's
inventories took to store; the profile holds it to the pace production's chip
measured ([ADR-044](../adr/ADR-044-telemetry-ingest.md)). A server that ran out of
memory stops answering or comes back as another process, which makes the night
invalid.

### In CI

- **E2E** runs on every push and gates `merge-to-main` (includes Lighthouse CI audits)
- **Bundle size** runs on every push and gates `merge-to-main` (size-limit gzip check)
- **Load tests** walk the everyday profile against staging nightly, and on
  `workflow_dispatch` (not on every push)
- **The performance domains** — catch-up on an ARM runner, then the three shape
  families, the volume sweep and the scaling sweep, each on throwaway runners —
  run nightly, last in the order, after the twenty-job pool the earlier batches
  hold has drained. Each domain is a workflow of its own, with its own slot,
  concurrency group, regression gate and alert, its legs run by
  [`perf-leg.yml`](../../.github/workflows/perf-leg.yml) on a runner whose processor
  is permitted ([ADR-107](../adr/ADR-107-where-a-run-happens.md)) and its night
  published, gated and alerted on by [`perf-trend.yml`](../../.github/workflows/perf-trend.yml),
  so one red leg turns only its own domain red
- **The endurance soak** runs weekly, on a throwaway runner of its own

The hour a cron names is not the hour a run starts: every scheduled run begins
four and a half to six and a half hours later, and the spacing compresses as it
slips. What the hour buys is a place in the order. The two runs that need the
staging namespace are kept apart by the claim they take on it rather than by the
gap between their crons — see
[`scripts/staging-lease.sh`](../../scripts/staging-lease.sh), which renews that
claim for as long as its holder is working and fails the run that lost it. With
the claim held, a run checks that staging's server is the one its own commit
builds ([`staging-version-check.sh`](../../scripts/staging-version-check.sh)),
reading the same paths the image build is decided by
([`image-inputs.sh`](../../scripts/lib/image-inputs.sh)). A night staging runs
another build is **not started**, and its alert names the build staging runs
and the commit the run was made from.
- **Browser performance evidence** comes from Lighthouse CI artifacts/summaries
  and the bundle-size gate; PageSpeed Insights is not part of the current CD
  workflow.

## Leak checks

**What they ask:** *did the operation give back what it took?*

Every functional test asks whether an operation produced the right answer. That
is a different question, and a leak passes it. A relay session that stranded two
goroutines every time it completed returned the right answer on every request,
for the life of the project, while the server walked up to its memory limit.

**Why no other gate saw it.** Each was blind for its own structural reason, and
the reasons are worth knowing because they are not specific to this defect:

| Gate | Why it stayed green |
|---|---|
| Coverage | The leaking line *executed*, so it counted as covered. |
| Benchmark trend | It measures allocations per operation. A leak allocates the same amount; only *retention* differs. |
| Mutation testing | Deleting the line changed no assertion in the suite, so the mutant was equivalent — a tree with the line removed passed every test, slightly faster. |

**What the test does.**
[`conservation_test.go`](../../server/tests/integration/conservation_test.go)
runs against **one** assembled server and, at several different session counts:

1. drives N relay sessions from start to finish;
2. reads the two resources the process actually holds — live goroutines, and
   retained heap;
3. plots those readings against the number of sessions completed, and fits a
   line through them.

**The assertion is that neither line rises** — zero retained per completed
session, within a stated tolerance. A falling line is goroutines or memory given
back, so only the rise is held.

**Why a slope and not a single reading.** A server starts goroutines that take no
context and never stop, and its store and connection pool add more. Any fixed
"goroutines should be ≤ N" figure has to guess at that constant and goes stale
the moment anything else in the process changes. A slope cancels the constant
out, and it states the property directly: *one more completed session should
cost nothing*.

**Where the tolerances come from.** Each is written in the file next to the two
measurements that bracket it — what the defect read, and what the fixed code
reads. For the relay that is 2.0 goroutines and 34 KiB per session with the bug,
0.0 and 1.8 KiB without it, so the tolerances sit at 0.5 and 8 KiB. A tolerance
nobody can justify is a flake waiting for a slow machine.

**Why the integration tier.** The test drives real WebSocket connections, and
that tier's seam is "what needs a transport".

**Two things run beside it.** A static guard in the pen-test gate refuses the
code shape that caused this before the test has to run, and the nightly load run
asks the same question of the deployed server under real load
([ADR-082](../adr/ADR-082-load-run-validity.md)). The
rule all three serve is
[`resource-conservation.md`](../../.claude/rules/resource-conservation.md).

## Speed checks

### Benchmarks

The standalone [benchmark workflow](../../.github/workflows/benchmark.yml) tracks hot-path
performance trends in VictoriaMetrics. Allocation metrics (`allocs/op`, `B/op`) are
deterministic and gate against the committed
[baseline](../../benchmarks/baseline.json); wall-clock `ns/op` is judged against the
anchor commit the baseline names, both run in turns on one runner, because shared
GitHub runners differ from night to night. See [CI Pipeline](./CI-Pipeline.md) for the
gate semantics.

| Language | What's Benchmarked | Tool |
|----------|--------------------|------|
| Go | Protocol codec, cert signing, handshake, alert admission, and the relay forwarding a keystroke and a file piece through the WebSocket adapter | `testing.B` + `-benchmem` |
| Rust | Frame/handshake encode/decode; the direct link carrying a frame both ways and the send limit's interval; Edge Sentinel detection, redaction, evidence and RSS probe, and the sampler's CPU time; the local metrics store's commit window, hour read and reopen | Criterion 0.8 |

The relay benchmark replays a prepared frame through the production adapter on an in-memory
connection, so it measures the per-message work with no socket or peer goroutine. The sampler
waits between two CPU readings by design, so its benchmark measures the process CPU time it
spends rather than the wall time it takes.

#### Running them locally

```bash
# What the gauntlet runs: Go allocations against the CI baseline, every Rust suite once,
# its benchmark names held to the baseline's
bash scripts/benchmark-local-check.sh go
bash scripts/benchmark-local-check.sh rust

# Full timings
cd server && go test -bench=. -benchmem -run='^$' ./internal/...
cd agent && cargo bench -p mesh-protocol -p mesh-agent-core -p edge-tsdb --bench '*'
```

#### Regressions

The committed [`benchmarks/baseline.json`](../../benchmarks/baseline.json) holds CI's own
readings and no other: each row is the median of the nightly runs that measured the code it
describes, and it names every benchmark the suites run. A benchmark CI has not measured yet
carries its name alone, until a baseline run with the workflow's `update-baseline` input
includes it. A row may carry a `history_from` date instead of numbers: the nights before it
are ignored, and from the third CI night after it the row's allocations are held to those
nights' median. Every commit holds its Go allocations to the baseline in the gauntlet, at
the processor count the nightly runs at, where a workstation allocates as CI's runner does;
time per call depends on the machine and is judged by the nightly alone, against the anchor
commit on the same runner. Allocation regressions above the baseline tolerance fail the
workflow, and so does a slowdown against the anchor that benchstat finds significant and past
the limit, or a named benchmark missing from the night
([CI Pipeline](./CI-Pipeline.md#benchmark-trend)); every series is graphed on the Grafana
**Benchmark Trends** dashboard.

### Bundle size

`size-limit` with `@size-limit/file` enforces gzip size budgets on the production build output. Configuration: `web/.size-limit.json`.

```bash
# Check bundle size locally
cd web && npm run build && npm run size
```

### Lighthouse

After E2E tests, Lighthouse CI audits `/login` with 3 runs (desktop, no throttling). Accessibility and best-practices failures are hard errors; performance is warn-only due to CI runner variance. Configuration: `web/.lighthouserc.json`.

```bash
# Run locally (requires server at localhost:8080)
npm install -g @lhci/cli
cd web && lhci autorun
```

## Fuzzing

The agent's untrusted-input surfaces each have a coverage-guided cargo-fuzz /
libFuzzer target in [`agent/fuzz/fuzz_targets/`](../../agent/fuzz/fuzz_targets/):
[`decode.rs`](../../agent/fuzz/fuzz_targets/decode.rs) asserts arbitrary bytes
never panic [`Frame::decode`](../../agent/crates/mesh-protocol/src/codec.rs), and
[`link_pieces.rs`](../../agent/fuzz/fuzz_targets/link_pieces.rs) feeds the direct
link's reassembler hostile pieces and its candidate filter hostile candidate
lines, holding both to no panic and memory within one 4 MiB frame. libFuzzer
needs a nightly toolchain. The bounded session runs as `make fuzz-rust` locally,
and as the `fuzz` job in [`ci.yml`](../../.github/workflows/ci.yml) on every push
and pull request, beside the end-to-end job: a crash fails the job, and
`merge-to-main` waits on it. `make fuzz-rust` runs every target the crate names, after a crash too, and
keeps each one's output; the run's summary
([`fuzz-summarize.sh`](../../scripts/fuzz-summarize.sh)) opens with its purpose,
then gives per target the runs, the time, the code paths reached, the inputs kept
and the crashes found, naming a crash's input file. A local run adds the inputs
it kept to the corpus directories; only minimized crashes are committed.

The always-run guards on stable are
[`decode_corpus_test.rs`](../../agent/crates/mesh-protocol/tests/decode_corpus_test.rs)
and [`link_pieces_corpus_test.rs`](../../agent/crates/mesh-protocol/tests/link_pieces_corpus_test.rs):
each replays every seed in its target's directory under
[`agent/fuzz/corpus/`](../../agent/fuzz/corpus) (crafted edge cases per branch, a
real encoded frame, plus any minimized crash) under plain `cargo test`. A crash
the fuzzer finds is minimized and committed back into that corpus, so
the stable replay re-runs it forever.

The server side of the same surface uses Go's native fuzzing in
[`codec_fuzz_test.go`](../../server/internal/protocol/codec_fuzz_test.go):
`FuzzReadFrame` holds the envelope parser to "no panic, and no allocation past
`MaxFrameSize`", and `FuzzDecodeControl` holds the msgpack decoder to "decode or
error, never panic". Both seed from the committed goldens — `FuzzDecodeControl`
peels the envelope first so the fuzzer starts on msgpack-shaped input — plus
hand-written edge cases for empty, truncated and unknown-type frames. Under
plain `go test` the seed corpus runs as a normal test; each doc comment carries
the `-fuzz` invocation for an extended local session.
