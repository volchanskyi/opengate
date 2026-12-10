# Wire Protocol

- [Frame format](#frame-format)
  - [Frame types](#frame-types)
- [Handshake](#handshake)
  - [Close codes](#close-codes)
- [Control messages](#control-messages)
  - [Message variants](#message-variants)
  - [Certificate messages](#certificate-messages)
  - [The sign-in line](#the-sign-in-line)
  - [Request errors](#request-errors)
  - [Alert rules, breaches and coverage](#alert-rules-breaches-and-coverage)
  - [Alerts and their evidence](#alerts-and-their-evidence)
  - [Capabilities](#capabilities)
  - [Log entries](#log-entries)
  - [Data frame types](#data-frame-types)
- [Rust and Go compatibility](#rust-and-go-compatibility)
  - [Where the fixtures live](#where-the-fixtures-live)

## Frame format

All control messages are wrapped in a framed transport:

```
┌──────────────┬─────────────────────┬───────────────────────┐
│ Frame Type   │ Payload Length      │ Payload               │
│ (1 byte)     │ (4 bytes, BE)       │ (variable)            │
└──────────────┴─────────────────────┴───────────────────────┘
```

### Frame types

| Type Byte | Name | Payload |
|-----------|------|---------|
| `0x01` | Control | MessagePack-encoded control message |
| `0x02` | Desktop | MessagePack-encoded `DesktopFrame` (screen capture) |
| `0x03` | Terminal | MessagePack-encoded `TerminalFrame` (terminal I/O) |
| `0x04` | File | MessagePack-encoded `FileFrame` (file transfer chunk) |
| `0x05` | Ping | None (single byte, no length/payload) |
| `0x06` | Pong | None (single byte, no length/payload) |

Ping and Pong are special: they consist of a single byte with no length prefix or payload.
Either side may ping on the control stream; the agent answers a ping and its loop
carries on, and the server reads a pong from an older connection as proof that a
second live machine holds the identity.

## Handshake

The handshake uses **raw binary encoding** (not MessagePack) and occurs before
any framed messages. The agent opens the control stream and speaks first; the
server branches on the first handshake byte:

```mermaid
sequenceDiagram
  participant Agent
  participant Server

  alt cold start or fallback
    Agent->>Server: AgentHello (0x11)
    Server-->>Agent: ServerHello (0x10)
  else fast-path reconnect
    Agent->>Server: SkipAuth (0x14)
    Note over Agent,Server: server sends no handshake reply when cached CA hash is current
  end
  Note over Agent,Server: framed MessagePack begins after handshake
```

The handshake type bytes are `0x10` (`ServerHello`), `0x11`
(`AgentHello`), `0x14` (`SkipAuth`), and `0x15` (`ExpectHash`). Both decoders
reject `0x12` and `0x13`. The canonical constants live in
[`server/internal/protocol/types.go`](../../server/internal/protocol/types.go) and
[`agent/crates/mesh-protocol/src/types/handshake.rs`](../../agent/crates/mesh-protocol/src/types/handshake.rs).

On the fast path the server accepts a cached fingerprint equal to any master key
it trusts, so a change of master key forces no full handshakes, and it refuses a
stale one by closing with code 2, after which the agent's next connection does
the full handshake.

### Close codes

A QUIC connection between agent and server closes with an application code,
named once on each side —
[`close_codes.go`](../../server/internal/protocol/close_codes.go) and
[`close_code.rs`](../../agent/crates/mesh-protocol/src/close_code.rs) — and
pinned to [`close_codes.json`](../../testdata/golden/close_codes.json):

| Code | Name | Meaning |
|---|---|---|
| 0 | Bye | Normal close by either side |
| 1 | Stream accept failed | The server could not accept the control stream |
| 2 | Handshake refused | On the fast path, a stale master-key fingerprint |
| 3 | Device deleted | Read exactly as an `AgentDeregistered` frame |
| 4 | Restricted session ended | Renewed, or the restricted session's time ran out |
| 5 | Certificate refused | Too old, superseded, unvouched, or never issued by this server |
| 6 | Replaced by a newer connection | A newer connection for the same device took over |

A deleted device is sent `AgentDeregistered` before code 3, and the server waits
for the agent to hang up — up to `removalOrderWait` in
[`admission.go`](../../server/internal/agentapi/admission.go) — before it closes,
so the frame is never discarded unsent.

## Control messages

After the handshake, all control messages use MessagePack encoding with internally tagged enums:

```rust
#[serde(tag = "type")]
enum ControlMessage {
    Register { ... },
    Heartbeat { ... },
    SessionRequest { ... },
    // ...
}
```

The `type` field is a string that identifies the variant, enabling cross-language deserialization between Rust (`rmp-serde`) and Go (`vmihailenco/msgpack`).

Unknown future control types are tolerated at the message-dispatch layer. The
Go server decodes the unknown `type` string and logs/ignores it without dropping
the agent connection. The Rust protocol crate decodes unknown server-to-agent
tags into `ControlMessage::Unknown`, allowing the agent control loop to ignore
the frame and continue. Malformed frames and oversized payloads remain fatal.

### Message variants

| Variant | Direction | Fields |
|---------|-----------|--------|
| `AgentRegister` | Agent → Server | `capabilities`, `hostname`, `os`, `arch`, `version` |
| `AgentHeartbeat` | Agent → Server | `timestamp` |
| `AgentHealthSummary` | Agent → Server | `ts`, `tenant_id`, `node_anomaly_rate`, `per_family_rates`, `recent_bitmask`, `sampler_ver`, `model_ver`, `breaches`, `rule_coverage` |
| `PushAlertRules` | Server → Agent | `rules` |
| `AgentMetricWindow` | Agent → Server | `ts`, `tenant_id`, `dims` |
| `LiveWindowStored` | Server → Agent | `ts` |
| `SessionAccept` | Agent → Server | `token`, `relay_url` |
| `SessionReject` | Agent → Server | `token`, `reason` |
| `SessionRequest` | Server → Agent | `token`, `relay_url`, `permissions`, `ice_servers` (omitted when empty) |
| `AgentUpdate` | Server → Agent | `version`, `url`, `sha256`, `signature` |
| `AgentUpdateAck` | Agent → Server | `version`, `success`, `error` |
| `AgentDeregistered` | Server → Agent | `reason` |
| `RenewCertificate` | Server → Agent | `reason` |
| `CertificateSigningRequest` | Agent → Server | `csr` |
| `CertificateIssued` | Server → Agent | `cert`, `ca_bundle` |
| `CertificateRefused` | Server → Agent | `reason`, `retry_after_secs` |
| `ComeBackLater` | Server → Agent | `retry_after_secs` |
| `CertificateInstalled` | Agent → Server | _(none)_ |
| `TrustBundle` | Server → Agent | `ca_bundle` |
| `RelayReady` | Bidirectional | _(none)_ |
| `DirectOffer` | Browser → Agent, on the relay | `sdp` |
| `DirectAnswer` | Agent → Browser, on the relay | `sdp` |
| `IceCandidate` | Bidirectional, on the relay | `candidate`, `mid` |
| `DirectRefused` | Agent → Browser, on the relay | `reason` |
| `DirectSwitch` | Bidirectional, on the relay | _(none)_ |
| `DirectFallback` | Bidirectional, on the relay | `received`, `received_screen`, `received_files` (each omitted when 0) |
| `DirectAck` | Bidirectional, on the link's typing channel | `received`, `received_screen`, `received_files` (each omitted when 0) |
| `MouseMove` | Browser → Agent | `x`, `y` |
| `MouseClick` | Browser → Agent | `button`, `pressed`, `x`, `y` |
| `KeyPress` | Browser → Agent | `key`, `pressed` |
| `TerminalResize` | Browser → Agent | `cols`, `rows` |
| `FileListRequest` | Browser → Agent | `path` |
| `FileListResponse` | Agent → Browser | `path`, `entries`, `more` (set on every page but the last) |
| `FileListError` | Agent → Browser | `path`, `error` |
| `FileDownloadRequest` | Browser → Agent | `path` |
| `FileUploadRequest` | Browser → Agent | `path`, `total_size` |
| `FileDownloadError` | Agent → Browser | `path`, `error` |
| `ChatMessage` | Bidirectional | `text`, `sender` |
| `RestartAgent` | Server → Agent | `reason` |
| `RequestHardwareReport` | Server → Agent | _(none)_ |
| `HardwareReport` | Agent → Server | `cpu_model`, `cpu_cores`, `ram_total_mb`, `disk_total_mb`, `disk_free_mb`, `network_interfaces` |
| `HardwareReportError` | Agent → Server | `error` |
| `RequestUpdate` | Agent → Server | _(none)_ |
| `UpdateCheckResponse` | Server → Agent | `available`, `version`, `url`, `sha256`, `signature` |
| `RequestChatToken` | Agent → Server | `device_id` |
| `ChatTokenResponse` | Server → Agent | `url`, `token`, `expires_at` |
| `RequestDeviceLogs` | Server → Agent | `log_level`, `time_from`, `time_to`, `search`, `log_offset`, `log_limit`, `source`, `unit` |
| `DeviceLogsResponse` | Agent → Server | `log_entries` (Vec\<LogEntry\>), `total_count`, `has_more` |
| `DeviceLogsError` | Agent → Server | `error` |
| `RequestHealthWindow` | Server → Agent | `since_ts`, `limit` |
| `HealthWindowResponse` | Agent → Server | `summaries` |
| `DiscoveryReport` | Agent → Server | `ts`, `tenant_id`, `ports`, `services`, `db_engines`, `containers`, `packages`, `truncated` |
| `RequestDiscoverySlot` | Agent → Server | _(none)_ |
| `GrantDiscovery` | Server → Agent | _(none)_ |
| `DeferDiscovery` | Server → Agent | `retry_after_secs` |
| `DiscoveryStored` | Server → Agent | _(none)_ |
| `ResendDiscovery` | Server → Agent | _(none)_ |
| `SetMaintenanceMode` | Server → Agent | `enabled` |
| `MaintenanceApplied` | Agent → Server | `enabled` |
| `AgentAlert` | Agent → Server | `alert_id`, `rule_id`, `rule_version`, `severity`, `metric`, `value`, `window_start_ts`, `window_end_ts`, `observed_ts`, `backfilled`, `evidence_codec`, `evidence` |
| `AlertAnswer` | Server → Agent | `alert_id`, `reason` |

The Edge Sentinel telemetry variants are ingested by the server when received.
The agent sampler runs on every device
([ADR-056](../adr/ADR-056-maintenance-mode.md)); it pauses only while the
device is in maintenance mode. Server ingest ignores payload `tenant_id` for
authorization, resolves the device's authoritative tenant after handshake,
applies a telemetry payload cap and interval floor, and hands every reading to
the server's one writer, whose bounded queues drop and count what they cannot
hold. The source-of-truth payload definitions are the Rust
[`ControlMessage`](../../agent/crates/mesh-protocol/src/control.rs) enum and Go
[`ControlMessage`](../../server/internal/protocol/control.go) flat struct; the
store decision is [ADR-044](../adr/ADR-044-telemetry-ingest.md).

Live host metrics reuse `AgentMetricWindow`: the sampler folds its 1 s samples
into a 60 s window and emits one window per minute over a bounded channel that
drops under pressure, so a burst never backpressures the control stream. The
window goes out at the second of the minute the machine's id names
([`control_loop.rs`](../../agent/crates/mesh-agent/src/control_loop.rs),
`live_send_second`), so a fleet that reconnected together reaches the server
evenly. Once the store has accepted every reading of a window, or deliberately
refused the rest, the server answers `LiveWindowStored` carrying the window's own
`ts`, and the agent records that minute as confirmed. Each
`dims` entry is a host-resource series (`cpu.total`, `mem.used_percent`,
`disk.used_percent`, `net.rx_bps`, `net.tx_bps`, `disk.mounts_critical`, the five
`stall.*` vitals, `disk.await_ms` and `disk.queue_depth`) carrying that window's
average, and the five where a within-minute spike is the signal carry the maximum
too, under the same name suffixed `.max` (`cpu.total.max`,
`mem.used_percent.max`, `net.rx_bps.max`, `net.tx_bps.max`,
`disk.await_ms.max`). A minute's average hides a five-second freeze; its maximum
is what recovers it. The net dims are primary-interface throughput in
bytes/second (rounded to whole bytes so they stay on the lossless integer path).
The server writes only these eighteen names — a dim outside the vocabulary is
dropped and counted, so central cardinality is a property of the contract rather
than of what an agent sends. The two disk capacity dims are a per-mount
reduction ([`sampler.rs`](../../agent/crates/mesh-agent-core/src/ml/sampler.rs)):
**`disk.used_percent` is the fullest mount**, not a pooled average over every
mount's bytes, and `disk.mounts_critical` counts the mounts at or above the
critical-usage threshold (`MOUNT_CRITICAL_PERCENT` in the same file). Every mount
the platform lists takes part, network shares and removable media included. A
mount reporting no capacity takes part in neither number, and a host with no
measurable mount ships neither dim rather than a zero, because a dim a sample
could not read is absent from the window rather than substituted. The five
`stall.*` dims are the share of the last 60 s that tasks spent stalled on CPU,
memory and I/O, read from the kernel's own pressure accounting
([`pressure.rs`](../../agent/crates/mesh-agent-core/src/ml/pressure.rs)); a host
whose kernel publishes no such accounting ships none of them, for the same
reason. Because the kernel has already averaged each of those readings over
60 s, a stall dim carries the window's latest reading where the other dims carry
their mean. `disk.await_ms` and `disk.queue_depth` answer how *slow* the disks
are rather than how full — average service time per I/O and average outstanding
I/Os, each from the worst device chosen independently, derived from the kernel's
per-device counters ([`diskperf.rs`](../../agent/crates/mesh-agent-core/src/ml/diskperf.rs)).

The same sampler ranks what is running for an alert's evidence. A process's
processor share is the processor time it gained since the previous sample, over
the wall time between the two samples times the host's cores, held to 0–100
([`sampler.rs`](../../agent/crates/mesh-agent-core/src/ml/sampler.rs)). A process
is keyed by its id and start time, so a reused id starts over, and it has no share
on its first sample. Only processes are ranked — the platform also lists each
thread, carrying its whole process's memory — busiest first, an unmeasured
process after every measured one.
A containerized agent ships neither, because those counters are host-wide and
would report its neighbours' I/O as its own, and a device that completed no I/O
in the interval ships no service time rather than a zero that would read as
instantaneous. The 60 s fold matches reconnect-backfill's roll-up exactly, values
and maxima alike, so a live point and a later gap-filled point for the same
`(dim, ts)` land in one series. On the on-demand log query, `RequestDeviceLogs.source` selects the log
source (`host` resolves the platform system log, journald on Linux; empty or
`self` reads the agent's own files) and `unit` narrows host logs to one emitting
unit; `DeviceLogsResponse.has_more` is set when the agent stopped adding lines
to stay under the server's message ceiling, and the next page starts after the
lines received; `DeviceLogsResponse.available_units` enumerates the source's distinct units
for the UI unit dropdown. The `source` vocabulary is the extension point for a
further platform's log reader and is wider than any one agent implements — an
agent that names a source it has no reader for gets `DeviceLogsError` naming that
source, never an empty page and never another source's records.

`DiscoveryReport` carries a non-intrusive, read-only host profile: listening
ports (transport, port, owning process basename), host services (systemd unit
name + run state), database engines inferred from listening
ports (engine family + port, no probe), containers from a local runtime
(runtime, image, name, state), and installed packages (name, version). Each
category is per-device bounded on the agent, and `truncated` is set when any hit
its cap; the payload never carries a bound address, connection string, or
credential. The agent's discovery task profiles on a long interval and forwards a
report over a bounded channel **only when the profile differs** from the last one the
server stored, whose fingerprint the agent keeps in its local store
([ADR-052](../adr/ADR-052-agent-local-store.md)); an agent without a local store
compares with the last report it forwarded. A steady host is silent across restarts,
a burst never backpressures the control stream, and an empty profile is never sent.
The fingerprint is a fixed recipe over the profile's bytes, so every agent build
reads the same value
([`discovery/mod.rs`](../../agent/crates/mesh-agent-core/src/discovery/mod.rs)). The
server assigns the authoritative tenant, so the agent leaves `tenant_id`
empty.

### Certificate messages

Renewal runs on the live control connection
([ADR-128](../adr/ADR-128-machine-identity-lifecycle.md)). The server sends
`RenewCertificate` with a reason — `due`, or `authority-change` during a change of
master key — and waits for the answer; the agent replies with a
`CertificateSigningRequest` carrying a DER CSR for a fresh P-256 key. The server
answers `CertificateIssued` — the DER certificate and the PEM trust bundle — or
`CertificateRefused` with a reason and, when it is the daily limit, the seconds to
wait. The agent sends `CertificateInstalled` once the new identity is saved,
which makes it the device's current certificate. The server also sends
`TrustBundle` at each registration, and the first `TrustBundle` or
`CertificateIssued` on a connection is the agent's proof that the server accepted
its identity. The reasons are the `reason*` and `refused*` constants in
[`renewal.go`](../../server/internal/agentapi/renewal.go).

### The sign-in line

The server runs a few sign-ins at once and holds the rest of the machines that sent
their `AgentRegister` waiting, connected, each customer's machines in arrival order
and the customers taking turns
([ADR-131](../adr/ADR-131-sign-in-line.md)). A machine that arrives when the line
is full is answered `ComeBackLater` with `retry_after_secs`, a random whole number of
seconds up to the line's length; the server then closes the connection once the
machine hangs up. The agent hangs up at once, waits `retry_after_secs` seconds plus up
to a second of its own jitter, and dials again
([`control_loop.rs`](../../agent/crates/mesh-agent/src/control_loop.rs)). Every
agent understands it, so the server sends it with no capability check.

While the line is full, a new dial is refused before its TLS handshake with QUIC's
`CONNECTION_REFUSED` ([`sign_in_line.go`](../../server/internal/agentapi/sign_in_line.go)).
The agent reads it as a server it could not reach and dials again on its own backoff
([`control_loop.rs`](../../agent/crates/mesh-agent/src/control_loop.rs)).

### Request errors

An agent that does not run a log or hardware request answers
`DeviceLogsError` or `HardwareReportError` with one of two texts, defined once on
each side ([`request_errors.go`](../../server/internal/protocol/request_errors.go),
[`request_error.rs`](../../agent/crates/mesh-protocol/src/request_error.rs)) and
pinned to [`request_errors.json`](../../testdata/golden/request_errors.json):
`busy`, when another request of its kind still runs, and `timed out`, when the
agent stopped it at its own deadline. The API answers them with `409` and `504`.

### Alert rules, breaches and coverage

`PushAlertRules` carries the ruleset the agent evaluates locally, resolved
against the machine's place in the tenancy ladder so a rule tuned for one
customer or one office reaches the machines it was tuned for. **A rule is data in
a closed grammar, never code** — an agent executing server-supplied code would be
a supply-chain weapon aimed at every customer estate — so everything a rule can
say is expressible in [`ThresholdRule`](../../agent/crates/mesh-protocol/src/control.rs)
and analysable from its declared fields alone.

Each rule names its own revision, how bad its alerts are, a metric, a
comparator, a fire threshold, a hysteresis `clear` boundary on the safe side of
it, and the seconds a breach must hold before it fires.

The first two travel because the machine puts them on every alert the rule
raises. An alert is identified by the machine, the rule, that revision and the
window it fired for, so a machine that was never told which revision it is
running could raise nothing the server accepts; and a queue ordered by severity
cannot order an alert that states none.

`AgentRegister` is the first control message on every connection; the server
closes one that opens with anything else. `PushAlertRules` is sent as a machine
registers, and again whenever an administrator changes what that customer's
machines should be running. A healthy
link is held open indefinitely, so a change that waited for the next
registration would wait for something unrelated to break it.

Beyond that a rule declares:

| Field | Meaning |
|---|---|
| `predicate` | How the compared number is derived: `Instant` (the reading itself), `Rate` (change per second across the window), `WindowMax`, `WindowMean` |
| `window_secs` | Seconds the predicate spans — zero for `Instant`, and at most `MAX_RULE_WINDOW_SECS` otherwise |
| `all` | Extra conditions that must hold at the same instant, at most `MAX_RULE_TERMS` of them, each with its own metric, comparator, boundaries, predicate and window |

The bounds are what make a rule's cost computable before it reaches an endpoint:
[`rule_cost`](../../agent/crates/mesh-agent-core/src/alerts/evaluator/mod.rs) answers how
many readings a rule retains and may touch, from its declared fields alone. A
shape outside the grammar — a window past the bound, a windowed predicate with no
window, an instant one carrying a window it would ignore, more extra conditions
than allowed — is refused by name rather than attempted.

A rule may watch any of the vitals dimensions, under its canonical name or under
an alias; what each dimension means and which aliases resolve to which name are
in [Device Health](../product/Device-Health.md#the-vitals-contract). The
vocabulary and its aliases live in one place per side
([Rust](../../agent/crates/mesh-protocol/src/control.rs),
[Go](../../server/internal/protocol/rules.go)) and are pinned together by the
`go_control_push_alert_rules.bin` fixture, which the server generates from its own
vocabulary and the agent decodes asserting the resolved set is exactly its own. A
metric outside that vocabulary never fires.

`AgentHealthSummary.breaches` carries the rules firing when the summary was
built, each naming the **canonical** metric whatever the rule was written in, so
one reading is only ever recorded under one name.

`AgentHealthSummary.rule_coverage` carries what every installed rule is *doing* on
that device — `Active`, `Unsupported` or `Throttled`. What each state means, and
why a device reporting none of them is `unknown` to the server rather than to
itself, is in
[Alerts and Rules](../product/Alerts-and-Rules.md#threshold-alerts). The field is
omitted when there is nothing to say; the server reads an absent field as this
device having reported nothing.

### Alerts and their evidence

`AgentAlert` is the alert transport, and the only one. The server keeps no
high-resolution history behind a signal and has no path for asking the device
afterwards, so an alert is **self-contained**: everything behind it is attached
at fire time or it does not exist anywhere. A second transport would be a second
source of truth for the same event.

`(device, rule_id, rule_version, window_start_ts)` identifies an alert
independently of the `alert_id` the device chose, so a reconnect that replays a
queued alert resolves to the row already written — a no-op rather than a second
row (see [Database](Database.md)). An alert missing any part of that identity is
refused at ingest rather than stored under a null that would duplicate on the
next reconnect, and so is one carrying a `severity` outside
`Info | Warning | Critical`, naming a rule this build does not ship, stamped
outside the clock window its kind is allowed, or carrying evidence that does not
decode. Each refusal is counted under its own reason
([`conn_alerts.go`](../../server/internal/agentapi/conn_alerts.go)); see
[Monitoring](../infrastructure/Monitoring.md). `severity` and `backfilled` are always present on the
wire, so "nothing said" and "not serious" never look alike.

An agent advertising `AlertAnswers` is answered once per alert with
`AlertAnswer`, naming the `alert_id` it offered and a `reason`: `Stored`,
`RefusedForGood` or `TryAgain`. An agent reads a `reason` it does not know as
`TryAgain`, so a later answer keeps the alert rather than losing it
([ADR-124](../adr/ADR-124-an-alert-reaches-the-queue.md)).

An alert's timestamps are refused rather than clamped, unlike a telemetry
sample's: `window_start_ts` is part of the identity above, so pulling it to a
bound would land the same alert on a different row every reconnect. `backfilled`
widens the backward bound to the reconnect-backfill retention, because a
retroactive finding over local history is legitimately months old.

`evidence` is [`AlertEvidence`](../../agent/crates/mesh-protocol/src/control.rs)
encoded as msgpack and compressed under the codec `evidence_codec` names. The
codec rides the message rather than being assumed, so a later one is additive and
a reader that does not know one says so instead of decoding nonsense. Today it is
`deflate-1` — DEFLATE, because the agent already has pure-Rust `miniz_oxide` for
the local TSDB's cold tier and the server reads it with stdlib `compress/flate`,
so the contract costs neither side a dependency.

The composition is **fixed**, not "as much as fits": two incidents a week apart
are only comparable if they were assembled the same way.

| Part | Bound |
|---|---|
| `ranked` | 8 dimensions the device's own correlation ranked, most anomalous first |
| `series` | the top 3 of those, ±5 min around the event, ≤ 512 readings each |
| `processes` | 10 [`EvidenceProcess`](../../agent/crates/mesh-protocol/src/control.rs) rows at the event instant: rank, basename, pid, `cpu_share` (the share of the whole host's processors, 0–100, absent until the agent has measured the process across two samples) and `mem` (resident bytes) |
| `log_samples` | 20 redacted host log lines, capped **before** redaction so a flood cannot buy CPU |

Size is decided after encoding, because how large evidence compresses to is not
knowable before. Evidence over the cap in
[`compose_evidence` / `encode_evidence`](../../agent/crates/mesh-agent-core/src/alerts/evidence.rs)
gives up its least valuable parts in a fixed order — log samples, processes,
series readings, whole series, and the ranking last and never entirely — and sets
`truncated`. Going over the cap costs the alert its tail; it never costs the
alert, because a machine in trouble still needs to say so. The alert path
therefore carries its own payload bound, sized as the evidence cap plus a stated
envelope allowance, so an alert holding the largest legal evidence is admitted
rather than refused by a bound borrowed from the telemetry path.

Every free-text field is redacted on the device
([ADR-046](../adr/ADR-046-logs-stay-on-the-machine.md)) — log lines, process
basenames, and dimension labels alike. The server's own guard is defence in
depth, not the guarantee.

`SetMaintenanceMode` carries the server's desired maintenance state for the
device (`enabled`), pushed on the Active↔Maintenance transition and, for a device
already in maintenance, on reconnect. The agent applies it — suppressing the
sampler, discovery, and alert evaluation while `enabled` is true —
and echoes `MaintenanceApplied { enabled }` as its applied-state report. Both
carry an explicit boolean, so a `false` (resume) is distinct from an absent field.
`SetMaintenanceMode` is universal control and is not capability-gated; the agent
resets to Active on every registration and suppresses only when the server pushes
`true`. See [ADR-056](../adr/ADR-056-maintenance-mode.md).

### Capabilities

`AgentRegister.capabilities` is the negotiation surface for additive
server-to-agent control messages. The server must not send a new
server-to-agent variant unless the connected agent advertised the matching
capability. Current additive gates:

| Capability | Gates |
|------------|-------|
| `HardwareInventory` | `RequestHardwareReport` |
| `DeviceLogs` | `RequestDeviceLogs` |
| `HealthWindow` | `RequestHealthWindow` |
| `Backfill` | `GrantBackfill`, `DeferBackfill`, `MetricBackfillAck`, `RequestLocalHistory` |
| `LiveConfirmations` | `LiveWindowStored` |
| `DiscoveryTurns` | `GrantDiscovery`, `DeferDiscovery`, `DiscoveryStored`, `ResendDiscovery` |
| `ResendRequests` | `DeferBackfill` carrying `since_ts` |
| `ThresholdAlerts` | `PushAlertRules` |
| `AlertAnswers` | `AlertAnswer` |
| `Alerts` | _(no server-to-agent message)_ |
| `DirectChannels` | _(no server-to-agent message)_ |

Catch-up is one exchange under `Backfill`. A `RequestBackfillSlot`, which carries
no fields and is sent once the agent finds a batch owed, is answered
`GrantBackfill`, a pace and a deadline; the server reads an older agent's request,
which carried a sample count and an oldest time, the same way. Each `MetricBackfillBatch` is answered
once: `MetricBackfillAck`, echoing its tier and cursor, when every reading was
stored or deliberately filtered, and `DeferBackfill` with a `retry_after_secs`
otherwise, after which the agent sends the same batch again
([`conn_backfill.go`](../../server/internal/agentapi/conn_backfill.go)). The agent
sends only minutes the server never confirmed, by `MetricBackfillAck` or
`LiveWindowStored`, and a batch with no answer within its deadline goes again
after a growing wait
([`backfill_loop.rs`](../../agent/crates/mesh-agent/src/backfill_loop.rs)). A
`DeferBackfill` with a non-zero `since_ts`, sent only to an agent advertising
`ResendRequests`, asks for everything after that second again: the server sends
it after the reading store restarts, and after its live queue dropped that
machine's readings ([ADR-044](../adr/ADR-044-telemetry-ingest.md)).

An inventory is one exchange under `DiscoveryTurns`. An agent with a changed profile
sends `RequestDiscoverySlot`, which carries no fields; the server answers
`GrantDiscovery` while one of its few places is free, and otherwise `DeferDiscovery`
with `retry_after_secs`, a random whole number of seconds from one to the sign-in
line's thirty, after which the agent asks again
([`discovery_line.go`](../../server/internal/agentapi/discovery_line.go)). Granted, the
agent sends its `DiscoveryReport`; a grant whose report has not arrived 60 s later
lapses, and its place goes to the next agent to ask. The report is answered
`DiscoveryStored` once stored and `ResendDiscovery` when the store failed or ran past
its limit, or when the agent held no place, its grant lapsed included
([`conn_discovery.go`](../../server/internal/agentapi/conn_discovery.go)). On
`DiscoveryStored` the agent records the report's fingerprint in its local store; on
`ResendDiscovery` it clears it and profiles again at once, which sends the report. The
server also sends `ResendDiscovery` when an agent advertising `DiscoveryTurns` signs in
and its device holds no inventory
([`discovery_turns.rs`](../../agent/crates/mesh-agent/src/discovery_turns.rs) is the
agent's side).

`Discovery` and `Alerts` gate no server-to-agent message; the agent advertises
each to signal what it emits — `DiscoveryReport` inventory and self-contained
`AgentAlert`s respectively — so the server knows to ingest them.
`DirectChannels` reaches the browser on the device record: the session tab opens
the direct link's `typing`, `screen` and `files` channels only for a host that
lists it, and one `session` channel otherwise.

Tolerant unknown-message decoding is a backstop for mixed fleets; capability
gating is the primary safety mechanism.

### Log entries

The `DeviceLogsResponse` message carries an array of `LogEntry` structs:

| Field | Type | Description |
|-------|------|-------------|
| `timestamp` | string | ISO 8601 timestamp of the log line |
| `level` | string | Log level (`TRACE`, `DEBUG`, `INFO`, `WARN`, `ERROR`) |
| `target` | string | Rust tracing target (module path) |
| `message` | string | Log message body |

The agent parses daily-rotated log files written by `tracing-subscriber` and returns matching entries. The server redacts known secrets from the bounded response and streams it straight back to the requesting administrator; nothing is persisted centrally (see [ADR-046](../adr/ADR-046-logs-stay-on-the-machine.md)).

### Data frame types

**DesktopFrame**: `sequence`, `x`, `y`, `width`, `height`, `encoding` (Raw/Zlib/Zstd/Jpeg/H264Idr/H264Delta), `data` (raw bytes)

**TerminalFrame**: `data` (raw bytes)

**FileFrame**: `offset`, `total_size`, `data` (raw bytes, 256 KiB pieces). The browser sends a `FileDownloadRequest` control message, then the agent reads and sends one piece at a time as its files lane drains, and ends a failed or refused download with `FileDownloadError`. A session runs one download at a time. The browser hands each piece to its service worker, which saves it as an ordinary browser download, or, for View, keeps a file of up to 1 MiB for the in-browser viewer. Empty files produce a single frame with `total_size: 0` and empty `data`.

The six `Direct*`/`IceCandidate` relay messages set up, switch and drop the direct link, and are never numbered; an `IceCandidate`'s `mid` names the media section of the browser's offer; every other frame is session data, which each channel of the link numbers on its own and `DirectAck` confirms, a count per channel. The link's channels are labelled `typing` (control, terminal and every other frame), `screen` (desktop frames) and `files` (file frames); a host without the `DirectChannels` capability gets one channel labelled `session` carrying them all, counted in `received`. On the link, a frame is cut into pieces of at most 16 KiB, and its own length header marks its end ([ADR-127](../adr/ADR-127-direct-link.md)).

## Rust and Go compatibility

Golden file tests guarantee bit-identical encoding between Rust and Go:

```
  Rust (encoder)                         Go (decoder)
       │                                      │
       │── generate fixtures ──►  testdata/golden/*.bin
       │                                      │
       │                          verify fixtures ──►  pass/fail
```

1. Rust tests serialize known messages to binary and write them to `testdata/golden/`
2. Go tests read the same files and deserialize, asserting field-level equality
3. Go reverse-golden tests serialize representative frames to `go_*.bin`
4. Rust reverse-golden tests read those files and assert field-level equality

This catches encoding drift in both directions. Unknown future control-type
fixtures are included for both agent-to-server and server-to-agent compatibility.
The CI pipeline sequences the golden verification job after the Rust test job
to ensure fixtures are always freshly generated.

### Where the fixtures live

```
testdata/golden/
├── control_message_*.bin    # Framed control messages
├── control_certificate_*.bin, go_control_*certificate*.bin, go_control_trust_bundle.bin
│                            # Renewal messages, both directions
├── close_codes.json         # QUIC close codes
├── request_errors.json      # Request error texts
├── desktop_frame.bin        # Desktop frame (Zstd encoding)
├── desktop_frame_jpeg.bin   # Desktop frame (Jpeg encoding)
├── handshake_*.bin          # Raw handshake messages
└── ...
```
