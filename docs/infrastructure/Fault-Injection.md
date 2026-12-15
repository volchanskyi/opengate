# Fault Injection

- [How faults are injected](#how-faults-are-injected)
- [Where faults are injected](#where-faults-are-injected)
  - [In the test harness](#in-the-test-harness)
  - [On the network link](#on-the-network-link)
  - [In the cluster](#in-the-cluster)
  - [At the edge](#at-the-edge)
  - [On the browser test stack](#on-the-browser-test-stack)
- [Harness actions](#harness-actions)
- [The nightly network drill](#the-nightly-network-drill)
  - [What the drill is held to](#what-the-drill-is-held-to)
- [Scenarios and expected outcomes](#scenarios-and-expected-outcomes)
  - [Recovery budgets](#recovery-budgets)
- [Safety rules](#safety-rules)
- [Tenant safety](#tenant-safety)
- [Gating the deploy](#gating-the-deploy)
- [Running the drills](#running-the-drills)
  - [Ownership](#ownership)
  - [Cleanup](#cleanup)
  - [Emergency removal](#emergency-removal)

This chapter is the single source of truth for OpenGate's fault-injection
harness. It freezes the contract that the Go fault suite, the ingress fault
profiles, the Kubernetes scenario runners and the nightly network drill build
against. The mechanism decision — no fault code in the shipped binary — is
recorded in [ADR-055](../adr/ADR-055-fault-injection.md).

## How faults are injected

Faults come from three disjoint places, never from code inside the server:

- **In-process app faults** run in the Go test harness (`_test.go` only). A test
  starts the real server in-process and substitutes a **fault-decorating port**
  for one of the consumer interfaces the server already depends on. This is the
  [`store_failure_test.go`](../../server/internal/api/store_failure_test.go)
  port-substitution idiom, extended to the other seams.
- **Deployed faults** come from three staging-scoped places outside the server:
  runner scripts driving `kubectl` and `helm` directly, ingress-nginx annotations
  at the edge, and a **link shaper** the drill's own machines send their traffic
  through. None of them runs code in the server, and none of them holds any
  privilege: the shaper is an ordinary unprivileged pod with two sockets.

Edge 5xx/timeout is injected at ingress-nginx (staging host annotations).

- **Browser-stack network faults** come from the two router containers on the
  throwaway compose stack the end-to-end suite runs against, which the specs
  drive from outside the programs behind them.

The shipped server binary therefore contains **zero fault-injection code**;
production and staging run the identical image.

## Where faults are injected

### In the test harness

Each harness surface is a real seam the server already exposes — a `ServerConfig`
consumer interface, the [FI0 `AgentControl`](../../server/internal/api/api.go) port,
the relay registry option, or the chi middleware chain. A test faults it at that
seam and asserts server-side behavior.

| Surface | Seam | Faulting technique | Test |
|---|---|---|---|
| `session.repository` | `ServerConfig.Sessions` ([`session.Repository`](../../server/internal/api/api.go)) | Substitute the fault-decorating `session.Repository` from [`faulttest`](../../server/internal/faulttest/ports.go). | [`TestFaultSuite_LiveSessionRefusedAtItsOpening`](../../server/internal/api/integration_fault_suite_test.go) |
| `device.repository` | `ServerConfig.Devices` ([`device.Repository`](../../server/internal/api/api.go)) | Substitute the fault-decorating `device.Repository` from [`faulttest`](../../server/internal/faulttest/ports.go). | the `TestFaultSuite_*` cases in [`integration_fault_suite_test.go`](../../server/internal/api/integration_fault_suite_test.go) |
| `api.before-handler` | chi middleware chain — `Recoverer` / `RequestTimeout(30s)` / `RateLimiter` in [`api.go`](../../server/internal/api/api.go) and [`middleware.go`](../../server/internal/api/middleware.go) | A handler-level fault, or the timeout handed in through `ServerConfig`. **Not a port** — do not substitute one. | [`TestFaultSuite_PanicRecovery`](../../server/internal/api/integration_fault_suite_test.go), [`TestInjectedRequestTimeoutReachesAPIRoutes`](../../server/tests/integration/middleware_ws_test.go) |
| `agent.control-write` | [`AgentControl`](../../server/internal/api/api.go) (four `Send*`, two `Request*Sync`, `Meta()`) | The harness breaks the agent's control stream it owns, by closing it or by writing a bad frame — there is no `Close()` on the seam. | the `TestControlStream_*` cases in [`control_stream_faults_test.go`](../../server/tests/integration/control_stream_faults_test.go) |
| `relay.registry` | [`relay.SessionRegistry`](../../server/internal/relay/relay.go) via [`relay.WithRegistry`](../../server/internal/relay/relay.go) | Inject a test-local registry through the constructor option: `degradedRegistry` in [`handlers_health_test.go`](../../server/internal/api/handlers_health_test.go) reports the store unreachable. `ServerConfig.Relay` is a concrete `*relay.Relay` and cannot be wrapped by an interface decorator — the registry option is the seam. | [`TestHealth_DrainsWhenRegistryDown`](../../server/internal/api/handlers_health_test.go), [`TestHealthz_LivenessIsDependencyFree`](../../server/internal/api/handlers_health_test.go) |
| `notifications.dispatch` / `amt.operator` | `ServerConfig.Notifier` / `ServerConfig.AMT` | **Candidate, non-gating.** No scenario drives them yet; add a harness case only when one does. | none |

The **gating core** in normal CI is `session.repository`, `device.repository`,
and the `api.before-handler` middleware. The two repositories are `ServerConfig`
interface ports; the Edge-Sentinel ports (`TelemetryReader`, `Inventory`,
`Purger`/`PurgeJobs`) and the notifier/AMT ports are candidate, non-gating.

### On the network link

The machine-facing QUIC path is faulted by putting a forwarder in it. The drill's
machines dial the name on the server's certificate; a `hostAliases` entry points
that name at the shaper instead of at the server pod, and the shaper forwards
every datagram on to the server with whatever impairment the scenario has
commanded. Enrolment goes to the Service by its fully-qualified name, which an
`/etc/hosts` entry for the short name does not intercept, so the shaper carries
UDP and nothing else.

| Surface | Impairment |
|---|---|
| machine↔server QUIC path | total outage, one-way packet loss, fixed delay each way, a shared bit-rate link, and re-addressing mid-connection |

The forwarder is [`server/tests/netfault/`](../../server/tests/netfault), built
for the node's architecture and copied into the pod the drill creates from
[`netfault-shaper-pod.sh`](../../deploy/scripts/netfault-shaper-pod.sh). Every
impairment draws from a seed recorded in the run's evidence, so two nights with
the same seed make the same decisions. A `go list -deps` assertion holds the
shaper out of the shipped server binary, in the pattern
[`noship_test.go`](../../server/internal/faulttest/noship_test.go) sets.

### In the cluster

Single-pod deletion and bad-rollout are driven by idempotent, staging-only runner
scripts, which drive the cluster's own API directly:

- **Pod deletion (C1)** — [`scripts/fault/pod-delete.sh`](../../scripts/fault/pod-delete.sh)
  deletes the staging server pod by the exact selector
  `app.kubernetes.io/instance=<release>,app.kubernetes.io/component=server` and
  asserts the Deployment returns a Ready replacement within the pod-recreation SLO.
- **Bad rollout (C2)** — [`scripts/fault/bad-rollout.sh`](../../scripts/fault/bad-rollout.sh)
  deploys a deliberately-failing revision (a nonexistent `image.tag`), asserts the
  rollout fails readiness, then `helm rollback`s and asserts the prior image is
  healthy within the rollback SLO. A `trap` safety net rolls back even on
  interruption, so staging never lingers on the bad revision.

Both refuse any namespace but `opengate-staging` and capture evidence
(`kubectl get events`, rollout status, pod state) to `EVIDENCE_DIR` for the drill
artifacts.

### At the edge

Edge 502/504/timeout is injected with version-controlled, staging-only
ingress-nginx annotation templates applied to the public staging host, then
restored. `502` is produced by making the **upstream unavailable** (backend
scaled to zero / pointed at a dead service), since the controller runs with
snippet annotations off ([`values.yaml`](../../deploy/ingress-nginx/values.yaml));
`504` is produced by shortening the ingress proxy-read and proxy-send timeouts
below what the backend takes to answer.

The templates and save/apply/restore tooling live in
[`deploy/fault/ingress/`](../../deploy/fault/ingress) — driven by
[`ingress-apply.sh`](../../scripts/fault/ingress-apply.sh) and
[`ingress-restore.sh`](../../scripts/fault/ingress-restore.sh), which refuse any
namespace but `opengate-staging` and restore the Ingress byte-identical (safe to
re-run from a cleanup `trap`). The chart can never ship a fault annotation:
[`policy/k8s/fault_injection.rego`](../../policy/k8s/fault_injection.rego) denies any
rendered manifest carrying a `fault.opengate.dev/…` key, checked against the
production render in `make lint-k8s`.

### On the browser test stack

The compose stack's office and home routers
([`router.sh`](../../deploy/router/router.sh)) stand between `agent-a`, the
browser server and the stack's internet network. A spec tells a router, through
[`stack.ts`](../../web/e2e/helpers/stack.ts), to keep or scramble the ports it
translates, to pass UDP, block it, or pass it only to the server's session
helper, and to hold the line to a rate and a round trip; every spec puts both
routers back when it ends. The routers are the only containers holding
network-admin rights, as
[ADR-055](../adr/ADR-055-fault-injection.md) allows for this stack alone, and
nothing there runs privileged. These faults prove the direct link's fallbacks,
its drops and its speed ([Testing](./Testing.md#the-direct-link)); the deployed
drills keep to staging.

## Harness actions

| Action | Behavior asserted | Test |
|---|---|---|
| `delay` | Context-aware timer that exits on cancellation; the delayed call then reaches the real repository, in the caller's own customer. | [`TestFaultSuite_DelayIsBoundedThenDelegates`](../../server/internal/api/integration_fault_suite_test.go), [`TestFaultSuite_SlowReadKeepsTheCustomer`](../../server/internal/api/integration_fault_suite_test.go) |
| `error` | Returns a typed boundary error; the handler maps it to the mapped HTTP status, and a concurrent unfaulted request is unaffected. | [`TestFaultSuite_RepositoryError`](../../server/internal/api/integration_fault_suite_test.go), [`TestFaultSuite_Isolation`](../../server/internal/api/integration_fault_suite_test.go), [`TestFaultSuite_LiveSessionRefusedAtItsOpening`](../../server/internal/api/integration_fault_suite_test.go) |
| `panic` | `middleware.Recoverer` turns the panic into a 500, and the **next request succeeds**. | [`TestFaultSuite_PanicRecovery`](../../server/internal/api/integration_fault_suite_test.go) |
| `connection-close` | The harness closes the concrete connection it owns and asserts **server-side cleanup**: sends surface an error, the device transitions to offline, and no goroutine leaks. Agent-side reconnect is proven by the nightly network drill, not here. | [`TestControlStream_SendAfterStreamCloseFailsAndReconciles`](../../server/tests/integration/control_stream_faults_test.go), [`TestControlStream_PartialFrameThenCloseDisconnectsAgent`](../../server/tests/integration/control_stream_faults_test.go), [`TestCatchUpSessionsConserveGoroutinesAndHeap`](../../server/tests/integration/catchup_conservation_test.go) |

## The nightly network drill

The link between a customer's machine and the server is the failure a remote
management product meets most often in the field, and it is the one the reconnect
backoff, the flap governor and the backfill engine exist to survive.
[`network-drill.yml`](../../.github/workflows/network-drill.yml) runs four
scenarios against it every night, driven by
[`network-drill.sh`](../../scripts/fault/network-drill.sh).

Two machines are behind the shaper at once. The **real machine** is the shipped
agent, taken as an artifact from the image build that produced the running
staging image, so the scenarios exercise the real backoff schedule and the real
backfill engine. The **simulated fleet** is twenty agents from
[`tests/loadtest`](../../server/tests/loadtest) — enough, in one tenant, to
queue against the catch-up batches the server writes at once per tenant.

The fleet stands in for a site rather than generating load, so the drill starts
it with three switches the load run leaves off: it comes back after its
connection breaks, it sends a catch-up batch again when the server tells it to
wait, and it carries a name of the drill's own. A load run wants the
opposite of the first two — a severance reported and a deferral shed, because
those are the things it is measuring — and the third is what lets the drill
count its own machines and remove them afterwards
([ADR-082](../adr/ADR-082-load-run-validity.md)).

Every scenario is three phases: baseline, fault, recovery.

| Scenario | The fault | What is measured |
|---|---|---|
| S1 | the site goes dark for a length drawn from the run's own seed, and comes back on a healthy link | whether the machine came back on its own, how long the site waited and how long the reconnect itself took, how much of the hole its absence left in the customer's charts filled in, and whether the alert it raised while nobody could hear it arrived afterwards |
| S2 | the same outage, recovered over a 2 Mbit/s uplink shared by every machine | the worst staleness of the live readings while the site catches up, how much of the herd was behind the link while it did, and whether any machine lost its connection doing it |
| S3 | the connection stays up and a fifth of what the machine sends is lost | whether the machine holds its connection or churns |
| S4 | a third of a second each way, then the machine returns on a new address | whether the session survives the new address, and — recorded separately — whether the machine reconnected instead |

S4's two numbers are recorded together on purpose. A migration that does not
happen and a link that breaks look identical from the outside: both end at the
idle timeout. Only the pair tells them apart.

S1 also makes the machine find something wrong while it is dark. Readings fill
back in afterwards, but an alert cannot: there is no high-resolution history
behind a signal to go back to and no path for asking the machine later, so an
outage that swallows one swallows the incident and nothing anywhere says the
machine was ever in trouble. The scenario aims a rule at what that machine's own
disk is actually doing rather than at a number written down here — a machine
whose disk is under the lowest line the rule allows cannot be armed, and the
scenario says it could not observe rather than reporting a pass.

S1's reconnect numbers are a pair for a related reason. What a site waits
through is measured from the moment the link is handed back to the moment the
machine is registered again, and most of that figure is where in its own timeout
cycle the machine happened to meet the restored link — so the reconnect the
machine itself performed is published beside it, measured from its last failed
attempt. Both come from the machine's own log, read on its own clock, and the
outage varies in length so the first has somewhere to land other than the same
value every night.

### What the drill is held to

- **A scenario that could not observe the system emits nothing.** A dead or
  unreachable shaper, a refused impairment, a status the drill could not read,
  a drop count that disagrees with the impairment commanded, and — for the
  thin-uplink scenario — a herd that is not behind the link all end the scenario
  with no row at all. Rows of zeroes pull a window median down, and one bad
  night would quietly cost two.
- **A machine that never came back is a reading, not an absence.** Every
  scenario that takes a machine offline publishes whether it returned, so the
  worst outcome those scenarios exist to find is a number the floors catch
  rather than a row that is simply missing.
- **Every figure is the scenario's own.** The shaper counts for the life of its
  process, so each scenario records where the totals stood when it opened and
  measures from there — both the rows it publishes about the link and the check
  that proves its fault reached the link at all
  ([ADR-082](../adr/ADR-082-load-run-validity.md)).
- **No privilege of any kind.** No node agent, no runtime socket, no added
  capability, no root.
- **Staging only.** The runner refuses any namespace but `opengate-staging`, and
  it takes the namespace lease before touching anything.
- **Against the build it was made from.** With the lease held, the drill checks
  that staging's server is the one its own commit builds
  ([`staging-version-check.sh`](../../scripts/staging-version-check.sh)). A
  night staging runs another build is not started, and the alert names the
  build staging runs and the commit the drill was made from.
- **It never gates a deploy.** The drill reports and trends. A regression turns
  the nightly red and raises a Telegram alert; nothing it finds blocks a release.
- **The link is handed back clear**, on every path out of a scenario including
  the ones that end badly.

Measurements reach VictoriaMetrics as `netdrill_*` series labelled by scenario
and victim, and render on the **Network Drill Trends** dashboard
([`network-drill-trend.json`](../../deploy/grafana/provisioning/dashboards/network-drill-trend.json)).
[`network-drill-regression-check.sh`](../../scripts/network-drill-regression-check.sh)
compares each night against a fourteen-day window and against absolute floors,
and says in its output which of the two it applied.

## Scenarios and expected outcomes

Executor legend: **H** = Go harness (in-process) · **IG** = ingress annotations ·
**RUN** = scenario runner script ([`scripts/fault/`](../../scripts/fault)) ·
**ND** = the nightly network drill through the link shaper.

| Scenario | Executor | Expected outcome | Recovery budget | Test |
|---|---|---|---|---|
| Slow API handler | H | A delayed repository call answers once the delay passes; the API-group `RequestTimeout(30s)` bounds what the client waits. | n/a | [`TestFaultSuite_DelayIsBoundedThenDelegates`](../../server/internal/api/integration_fault_suite_test.go), [`TestInjectedRequestTimeoutReachesAPIRoutes`](../../server/tests/integration/middleware_ws_test.go) |
| Handler panic | H | `500` response; process survives and the next request returns `2xx`. | next request | [`TestFaultSuite_PanicRecovery`](../../server/internal/api/integration_fault_suite_test.go) |
| Agent control-write fault | H | Send surfaces a typed error; device → offline; no goroutine leak. Agent reconnect is proven by ND, not here. | n/a | [`TestControlStream_SendAfterStreamCloseFailsAndReconciles`](../../server/tests/integration/control_stream_faults_test.go), [`TestCatchUpSessionsConserveGoroutinesAndHeap`](../../server/tests/integration/catchup_conservation_test.go) |
| Relay connection drop | H | Either side closing mid-stream closes the other; the relay drops the session and gives back its goroutines. | n/a | [`TestRelayFaults_BrowserClosesMidStream`](../../server/tests/integration/relay_faults_test.go), [`TestRelayFaults_AgentClosesWithBufferedTraffic`](../../server/tests/integration/relay_faults_test.go), [`TestRelaySessionsConserveGoroutinesAndHeap`](../../server/tests/integration/conservation_test.go) |
| Live session refused at its opening | H | A failed session lookup answers the browser's opening at once with `500` and opens nothing; the next opening after the fault clears carries the session. | next opening | [`TestFaultSuite_LiveSessionRefusedAtItsOpening`](../../server/internal/api/integration_fault_suite_test.go) |
| Edge 502 | IG | Public client gets the configured status; cleanup restores `2xx`. | on restore | the `ingress-502` drill: [`ingress-apply.sh`](../../scripts/fault/ingress-apply.sh), [`ingress-restore.sh`](../../scripts/fault/ingress-restore.sh) |
| Edge 504 | IG | The proxy read timeout is shorter than the backend takes; public client times out; cleanup restores `2xx`. | on restore | the `ingress-504` drill: [`ingress-apply.sh`](../../scripts/fault/ingress-apply.sh), [`ingress-restore.sh`](../../scripts/fault/ingress-restore.sh) |
| Pod deletion | RUN | Replacement pod ready within the **120 s** SLO; clients reconnect. | **≤ 120 s** | the `pod-delete` drill: [`pod-delete.sh`](../../scripts/fault/pod-delete.sh) |
| Bad rollout | RUN | Rollout fails readiness; Helm rollback restores the prior image healthy. | ≤ 180 s rollback | the `bad-rollout` drill: [`bad-rollout.sh`](../../scripts/fault/bad-rollout.sh) |
| Machine outage, healthy recovery (S1) | ND | The machine comes back unaided, the hole in its charts fills to at least 95 %, and the alert it raised in the dark opens a room in the customer's queue. | **≤ 120 s** for the site to be watching it again, **≤ 35 s** for the reconnect itself | S1 in [`network-drill.sh`](../../scripts/fault/network-drill.sh) |
| Machine outage, thin-uplink recovery (S2) | ND | Live readings stay fresh while the site catches up; no machine loses its connection. | ≤ 90 s staleness | S2 in [`network-drill.sh`](../../scripts/fault/network-drill.sh) |
| One-way packet loss (S3) | ND | The machine holds its connection; no offline transition, no flap. | n/a — held throughout | S3 in [`network-drill.sh`](../../scripts/fault/network-drill.sh) |
| Satellite delay and re-addressing (S4) | ND | The connection stays open at 300 ms each way, and the session survives the machine returning on a new address. | ≤ 90 s after the change | S4 in [`network-drill.sh`](../../scripts/fault/network-drill.sh) |

### Recovery budgets

The pod-recreation SLO is fixed at **120 s** (single-node `Recreate` + image pull
+ readiness on the shared free-tier ARM worker). The remaining budgets above are
**initial, deliberately generous** values so the drills gate from their first run
without flaky-gate false negatives; each is tightened toward the observed p95 as
runs accumulate. No clean-run-history waiting period applies — a drill gates
promotion from its first run.

## Safety rules

- No fault code in the shipped binary; production and staging run the identical
  image. The Go fault suite lives only in `_test.go`, and the link shaper is a
  separate binary a `go list -deps` assertion keeps out of the server's
  dependency graph.
- Every deployed fault is scoped to `opengate-staging`, and every runner refuses
  any other namespace.
- Every drill is bounded and removes what it created, verified on every path
  (`trap` + workflow `always()`); the network drill additionally asserts that no
  pod it created remains.
- There is no chaos endpoint or fault flag in the server — the absence of a
  compiled-in injector is asserted structurally by the fault suite's
  no-import rule, not measured as disabled overhead.

## Tenant safety

Tenancy is cross-cutting: every repository call runs in a tenant-scoped
transaction whose tenant comes from the request context (`dbtx`, JWT `tenant` claim,
per-tx `SET LOCAL app.current_tenant` — see [Database](../architecture/Database.md) and
[ADR-041](../adr/ADR-041-postgres-row-level-security.md)). Every harness fault
decorator **threads the request `context.Context` through unchanged**, so the
tenant GUC still propagates and a fault can never drop or cross a tenant
context. [`TestFaultSuite_SlowReadKeepsTheCustomer`](../../server/internal/api/integration_fault_suite_test.go) proves it: a
member's device list, held by a delay at the decorator, carries its own
customer's machine and no other customer's.

## Gating the deploy

Two disjoint CI surfaces gate promotion:

- The **Go fault suite** runs in normal CI / `make test` as an ordinary
  deterministic job — the in-process app-fault gate, needing no staging cluster.
- The **deployed drills** run after staging E2E as the `staging-fault-drills` job
  of [`cd.yml`](../../.github/workflows/cd.yml). Each drill runs one
  [`scripts/fault/`](../../scripts/fault) runner against `opengate-staging`,
  uploads its evidence directory as a run artifact, reverts every fault under
  `always()`, and verifies the staging Ingress is left free of any
  `fault.opengate.dev/…` annotation. The run's summary page carries the drill's
  result, the recovery time the runner recorded beside its budget, and whether a
  fault was left on the edge
  ([`drill-summary.sh`](../../scripts/fault/drill-summary.sh)).

Activation is **config-only**, by repository variable:

- `STAGING_FAULT_TESTS` — when `true`, the deploy pipeline runs the drill stage
  once staging has deployed, after E2E, and **gates production promotion** on it:
  a failed drill, and a drill stage skipped while the variable is `true`, block the
  deploy. Unset or `false` skips the stage and production proceeds.
- `STAGING_FAULT_PROFILE` — selects the enumerated scenario (`pod-delete`,
  `bad-rollout`, `ingress-504`, `ingress-502`); defaults to `pod-delete`.

The deploy pipeline is the workflow's only entry point, so every drill runs
against the staging deploy it gates. The pipeline hands the drill the image tag
it installed, and with the namespace held the drill checks staging still runs
it ([`staging-version-check.sh`](../../scripts/staging-version-check.sh)), so a
rollback to an older build is drilled as that build. The scenario is always one of that
enumerated allow-list: a runtime guard re-validates the `workflow_call` string so
a repository variable can never inject a free-form or out-of-band scenario.
On-demand network drills (packet loss/corrupt/partition on the QUIC path) are run
from their own tooling and are never wired into this gating path.

Because the deployed drills gate promotion when activated, their determinism is
mandatory: a flaky drill blocks deploys. Before an infra scenario is trusted for
CPU/mem/disk evidence, verify the live node scrape (`up`, node-exporter,
`/metrics`, ingress logs) in VictoriaMetrics first. See
[CI Pipeline](./CI-Pipeline.md) and [Continuous Deployment](./Continuous-Deployment.md).

## Running the drills

### Ownership

- **In-process app faults** — the Go fault suite
  ([`integration_fault_suite_test.go`](../../server/internal/api/integration_fault_suite_test.go),
  [`noship_test.go`](../../server/internal/faulttest/noship_test.go))
  over the [`faulttest`](../../server/internal/faulttest/ports.go) decorators. Owned
  by the server; changes ride normal TDD and `make test`.
- **Deployed drills** — the [`scripts/fault/`](../../scripts/fault) runners and the
  `staging-fault-drills` job of [`cd.yml`](../../.github/workflows/cd.yml). Each
  runner refuses any namespace but `opengate-staging`.
- **Ingress templates** — [`deploy/fault/ingress/`](../../deploy/fault/ingress).

### Cleanup

Every drill is self-cleaning, and cleanup is idempotent (safe to re-run):

- `pod-delete` — no residue; Kubernetes recreates the deleted pod.
- `bad-rollout` — a shell `trap` always `helm rollback`s to the captured good
  revision, even on interruption, so staging never lingers on the bad revision.
- `ingress-504` / `ingress-502` —
  [`ingress-restore.sh`](../../scripts/fault/ingress-restore.sh) returns the Ingress
  byte-identical / the Deployment to its saved replica count; with no saved state
  it is a no-op. The workflow runs it under `always()` and then asserts no
  `fault.opengate.dev/…` annotation remains.

### Emergency removal

To clear a lingering staging fault by hand, from a checkout with cluster access:

```bash
# Revert both ingress faults (a no-op if not applied):
NAMESPACE=opengate-staging scripts/fault/ingress-restore.sh edge-504
NAMESPACE=opengate-staging scripts/fault/ingress-restore.sh edge-502

# Roll a stuck bad rollout back to the last deployed revision:
helm rollback opengate-staging "$(helm history opengate-staging -n opengate-staging \
  -o json | jq -r '[.[] | select(.status == "deployed")] | last | .revision')" \
  -n opengate-staging --wait
```

To disable the gate entirely, set the `STAGING_FAULT_TESTS` repository variable
to `false` (or unset it): the deploy pipeline then skips the drill stage and
production promotion proceeds without it.
