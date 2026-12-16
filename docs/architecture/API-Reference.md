# API Reference

- [Interactive reference](#interactive-reference)
- [OpenAPI spec](#openapi-spec)
  - [Code generation](#code-generation)
  - [Strict server pattern](#strict-server-pattern)
  - [TypeScript client](#typescript-client)
- [Endpoints](#endpoints)
  - [Device logs](#device-logs)
  - [Device metrics](#device-metrics)
  - [Device inventory](#device-inventory)
  - [Maintenance mode](#maintenance-mode)
  - [Customers and the fleet filter](#customers-and-the-fleet-filter)
  - [Sites](#sites)
  - [Device list](#device-list)
  - [Fleet summary](#fleet-summary)
  - [Investigations](#investigations)
  - [Rules](#rules)
  - [Intel AMT](#intel-amt)
- [Rate limiting](#rate-limiting)
- [Authentication](#authentication)
- [Error format](#error-format)

## Interactive reference

The full API reference is available as an interactive [Scalar](https://github.com/scalar/scalar) viewer:

**[OpenGate API Reference](https://volchanskyi.github.io/opengate/docs/api/)**

The spec is automatically deployed to GitHub Pages on every push to `dev`.

## OpenAPI spec

The API is defined in `api/openapi.yaml` (OpenAPI 3.0.3). This file is the **single source of truth** — it generates both the Go server interface and the TypeScript client types.

### Code generation

| Target | Tool | Output |
|--------|------|--------|
| Go server | `oapi-codegen` (strict server + chi) | `server/internal/api/openapi_gen.go` |
| TypeScript client | `openapi-typescript` | `web/src/types/api.d.ts` |

```bash
# Regenerate Go server code
cd server && go generate ./...

# Regenerate TypeScript types
cd web && npm run generate:api
```

### Strict server pattern

The Go server uses `oapi-codegen`'s **strict server interface**. Each endpoint is a typed method that receives a request object and returns a response object — no manual JSON encoding/decoding:

```go
func (s *Server) GetHealth(ctx context.Context, _ GetHealthRequestObject) (GetHealthResponseObject, error) {
    return GetHealth200JSONResponse{Status: "ok"}, nil
}
```

Contract drift between the spec and the server becomes a compile error.

### TypeScript client

The web client uses `openapi-fetch` with generated types for fully-typed API calls:

```typescript
const { data, error } = await api.GET('/api/v1/sites');
// data is typed as Group[], error is typed as ApiError
```

## Endpoints

| Endpoint | Method | Auth | Description |
|----------|--------|------|-------------|
| `/api/v1/health` | GET | No | Health check |
| `/api/v1/auth/register` | POST | No | Register a new user and receive a JWT, for scripts |
| `/api/v1/auth/login` | POST | No | Login and receive a JWT, for scripts |
| `/api/v1/auth/session` | POST | No | Sign the console in: sets the session cookie and returns the user, tenant and forged-request value |
| `/api/v1/auth/session` | GET | JWT | The signed-in console's session, for a page that reloads |
| `/api/v1/auth/session` | DELETE | JWT | Sign the console out and clear its cookie |
| `/api/v1/auth/session/register` | POST | No | Register a new user and sign the console in |
| `/api/v1/users/me` | GET | JWT | Get current user |
| `/api/v1/users` | GET | JWT (admin) | List all users |
| `/api/v1/users/{id}` | DELETE | JWT (admin) | Delete a user |
| `/api/v1/users/{id}` | PATCH | JWT | Update user — admins can set `is_admin` and `display_name`; non-admins can update their own `display_name` only |
| `/api/v1/audit` | GET | JWT (admin) | List audit events (filterable) |
| `/api/v1/security-groups` | GET | JWT (admin) | List all security groups |
| `/api/v1/security-groups` | POST | JWT (admin) | Create a security group |
| `/api/v1/security-groups/{id}` | GET | JWT (admin) | Get group with members |
| `/api/v1/security-groups/{id}` | DELETE | JWT (admin) | Delete group (403 for system groups) |
| `/api/v1/security-groups/{id}/members` | POST | JWT (admin) | Add user to group |
| `/api/v1/security-groups/{id}/members/{userId}` | DELETE | JWT (admin) | Remove user from group |
| `/api/v1/push/subscribe` | POST | JWT | Subscribe to Web Push notifications |
| `/api/v1/push/subscribe` | DELETE | JWT | Unsubscribe from Web Push |
| `/api/v1/push/vapid-key` | GET | JWT | Get VAPID public key |
| `/api/v1/sites` | POST | JWT (admin) | Create a site under a customer |
| `/api/v1/sites` | GET | JWT | List sites, optionally narrowed by customer |
| `/api/v1/sites/{id}` | GET | JWT | Get a site |
| `/api/v1/sites/{id}` | DELETE | JWT (admin) | Delete a site; its devices stay with the customer, unfiled |
| `/api/v1/devices` | GET | JWT | One page of devices in hostname order, narrowed by customer, site, search and state ([Device list](#device-list)) |
| `/api/v1/devices/summary` | GET | JWT | Fixed-size fleet rollup for the dashboard (status tiles + edge-health bands) |
| `/api/v1/devices/{id}` | GET | JWT | Get a device (includes `capabilities` array) |
| `/api/v1/devices/{id}` | PATCH | JWT (admin) | Update device (file into a `site_id` in its own customer; the all-zeros UUID unfiles it) |
| `/api/v1/devices/{id}` | DELETE | JWT (admin) | Delete a device and purge all its telemetry ([Data Lifecycle](../product/Data-Erasure.md)) |
| `/api/v1/devices/{id}/restart` | POST | JWT | Restart agent on device (optional `reason` field) |
| `/api/v1/devices/{id}/session` | DELETE | JWT (holder or admin) | End the device's session; the live relay closes with "Ended by <name>" |
| `/api/v1/devices/{id}/hardware` | GET | JWT | Get hardware inventory for device (200 cached / 202 requested from agent) |
| `/api/v1/devices/{id}/logs` | GET | JWT (admin) | Get device log entries (on-demand via agent) |
| `/api/v1/devices/{id}/metrics` | GET | JWT | Downsampled numeric telemetry for a device window, on a request-derived bucket grid |
| `/api/v1/devices/{id}/inventory` | GET | JWT | Get the device's auto-discovered footprint (ports, services, DB engines, containers, packages) |
| `/api/v1/devices/{id}/incidents` | GET | JWT | The incidents this machine raised an alert into, paged by cursor |
| `/api/v1/investigations` | GET | JWT | The triage queue, newest activity first, paged by cursor |
| `/api/v1/investigations/{id}` | GET | JWT | One incident with its folded alerts and its timeline |
| `/api/v1/investigations/{id}/status` | POST | JWT | Move an incident through its lifecycle (`cause_code` required on resolution) |
| `/api/v1/investigations/{id}/assignee` | POST | JWT | Say who is working an incident, or hand it back to the queue |
| `/api/v1/investigations/{id}/comments` | POST | JWT | Add a note to an incident's timeline |
| `/api/v1/investigations/{id}/alerts/{alertId}/evidence` | GET | JWT | The decoded evidence one alert arrived with |
| `/api/v1/rules` | GET | JWT | The curated rule pack, its rollout state, and per-rule coverage |
| `/api/v1/sessions` | POST | JWT | Create a remote session; returns the relay address and the helpers, and `409` with the holder's name where another technician holds the device |
| `/api/v1/sessions` | GET | JWT | List sessions (requires `device_id` query param): the holder and the start time, no token |
| `/api/v1/sessions/{token}` | DELETE | JWT (holder or admin) | End a session; the live relay closes with "Ended by <name>" |
| `/api/v1/sessions/{token}/outcome` | POST | JWT (holder) | Report how the session's direct-link attempt ended, counted once per outcome |
| `/api/v1/amt/devices/{uuid}/power` | POST | JWT | Send AMT power command (on/cycle/soft-off/hard-reset) to the AMT connection identified by `uuid`, which must belong to a device in the caller's tenant |
| `/api/v1/enroll/{token}` | POST | No | Enroll agent: ignores the CSR's subject and returns the device number the server chose, its certificate, and the trust bundle |
| `/api/v1/server/ca` | GET | No | Get server CA certificate PEM |
| `/api/v1/enrollment-tokens` | POST | JWT (admin) | Create an enrollment token for a customer and, optionally, one of its sites |
| `/api/v1/enrollment-tokens` | GET | JWT (admin) | List enrollment tokens |
| `/api/v1/enrollment-tokens/{id}` | DELETE | JWT (admin) | Delete enrollment token |
| `/api/v1/updates/manifests` | GET | No | List agent update manifests |
| `/api/v1/updates/push` | POST | JWT (admin) | Push update to devices |
| `/api/v1/updates/status/{version}` | GET | JWT | Get update status for a version |
| `/api/v1/updates/signing-key` | GET | JWT | Get Ed25519 update signing public key |
| `/api/v1/server/install.sh` | GET | No | Get agent install script |
| `/api/v1/organizations` | GET | JWT | List the tenant's customers |
| `/api/v1/organizations` | POST | JWT (admin) | Add a customer |
| `/api/v1/organizations/{id}` | GET | JWT | Get one customer |
| `/api/v1/organizations/{id}` | PATCH | JWT (admin) | Rename, retire or restore a customer |
| `/api/v1/organizations/{id}` | DELETE | JWT (admin) | Delete a customer and its devices (refused for a tenant's last one) |
| `/api/v1/devices/{id}/organization` | PUT | JWT (admin) | Move a device to another customer in the same tenant |
| `/api/v1/tenants/{tenantId}/purge` | POST | JWT (admin) | Purge a whole tenant's telemetry (async, tenant-scoped; [Data Lifecycle](../product/Data-Erasure.md)) |
| `/api/v1/purge-jobs/{jobId}` | GET | JWT | Get purge job status |
| `/ws/relay/{token}` | GET | Token | WebSocket relay (bidirectional agent↔browser pipe) |

### Device logs

`GET /api/v1/devices/{id}/logs` brokers raw logs from the agent on demand via the QUIC control path. The request **blocks** until the agent returns a bounded response, which is redacted and streamed straight back; nothing is persisted centrally (see [ADR-046](../adr/ADR-046-logs-stay-on-the-machine.md)). Reading raw logs is an elevated action restricted to administrators, and every pull writes a `device.logs.read` audit event.

**Query Parameters**

| Parameter | Type | Default | Description |
|-----------|------|---------|-------------|
| `level` | string | _(all)_ | Filter by log level: `TRACE`, `DEBUG`, `INFO`, `WARN`, `ERROR` |
| `from` | string | _(none)_ | Start timestamp (ISO 8601) |
| `to` | string | _(none)_ | End timestamp (ISO 8601) |
| `search` | string | _(none)_ | Keyword search in log messages |
| `offset` | integer | `0` | Pagination offset |
| `limit` | integer | `300` | Page size (max `1000`) |

**Response Codes**

| Code | Meaning |
|------|---------|
| `200` | Bounded, redacted log entries returned |
| `401` | Unauthorized |
| `403` | Forbidden — administrator access required |
| `404` | Device not found or offline |
| `409` | A log request is already in progress for this device |
| `504` | Device did not return logs in time |

**200 Response Body**

```json
{
  "entries": [
    {
      "timestamp": "2026-04-02T10:15:30.123Z",
      "level": "INFO",
      "target": "mesh_agent::heartbeat",
      "message": "heartbeat sent"
    }
  ],
  "total": 42,
  "has_more": true
}
```

### Device metrics

`GET /api/v1/devices/{id}/metrics` returns column-oriented numeric telemetry for
a device window, read tenant-scoped from VictoriaMetrics
([`handlers_device_metrics.go`](../../server/internal/api/handlers_device_metrics.go)).

The time axis is derived from the request, not from what the store happens to
hold. `chooseStep` picks the smallest whole-second bucket that keeps the point
count within `max_points`, and
[`buildMetricGrid`](../../server/internal/api/metrics_grid.go) lays out exactly
`(to - from) / bucket_s` evenly spaced buckets from it. So the window selector
means something: a seven-day request over a device with twenty minutes of
telemetry returns seven days of buckets with one short run of values and `null`
everywhere else, rather than collapsing to the two points the store answered
with. `bucket_s` reports the width and the end instant is exclusive.

Both edges of the grid sit on a whole multiple of the step, and the range read
is issued at those two instants. That matters because VictoriaMetrics rounds an
unaligned start down to a step multiple once a query has enough points, so a
grid built independently of the query could disagree by one bucket and shift
every value. Issuing the read on the grid's own instants makes the rounding a
no-op; a sample that still arrives off the grid is counted on
`opengate_metrics_grid_misalignment_total` and logged, never dropped in silence.

The narrowest bucket is 60 s, the cadence a device writes its vitals on
([ADR-065](../adr/ADR-065-vitals.md)); a
finer one would ask the store for detail it does not hold. The optional `band`
computes min/max alongside the avg line, and the response labels its provenance:
`avg_of_60s` is min/max across the 60 s averages in the bucket, never host
extrema. The dims a device writes are the fixed vitals vocabulary — each gauge's
average, plus a `.max` for the four where a within-minute spike is the signal.

Clients must render `null` as a gap and never interpolate across one — a
straight line over a device-offline window is a reading nobody took. The uPlot
adapter does this with `spanGaps: false` on every drawn series
([`aligned-data.ts`](../../web/src/features/devices/charts/aligned-data.ts)).

**Response Codes**

| Code | Meaning |
|------|---------|
| `200` | Telemetry window (`t`, `series`, `downsampled`, `bucket_s`) |
| `400` | Invalid window (`to` not after `from`) |
| `401` | Unauthorized |
| `403` | Forbidden (the request carries no tenant scope) |
| `404` | Device not found (also the cross-tenant deny) |
| `503` | Telemetry not configured (no VictoriaMetrics URL) or the range query failed |

### Device inventory

`GET /api/v1/devices/{id}/inventory` returns the device's current
auto-discovered footprint — listening ports, host services, database engines,
containers, and installed packages — as a flat list of items each carrying a
`kind` discriminator. The rows come from the tenant-scoped
[`device_inventory`](Database.md) RLS table, populated from the agent's
[`DiscoveryReport`](Wire-Protocol.md); each report replaces the device's
footprint. It is descriptive attack-surface data only (never a credential or
connection string) and is visible to every member of the tenant, not just
administrators.

**Response Codes**

| Code | Meaning |
|------|---------|
| `200` | The device's inventory (`device_id`, `items`) |
| `401` | Unauthorized |
| `404` | Device not found (also the cross-tenant deny — a device in another tenant is not visible) |
| `503` | Inventory not configured |

### Maintenance mode

`POST /api/v1/devices/{id}/maintenance` toggles a device's maintenance state —
the server-authoritative desired state that quiets the agent's telemetry and
alerting during disruptive host work (see
[ADR-056](../adr/ADR-056-maintenance-mode.md) and
[Device Health](../product/Device-Health.md#maintenance-mode)). The body carries
the desired
`enabled` flag and an optional operator `reason`. It is a desired state, not a
live command, so it succeeds even when the agent is offline (no agent-connected
check), and every enter/exit is written to the audit log. Entry stamps
`maintenance_since`/`_by`/`_reason` on the `devices` row and pushes
`SetMaintenanceMode` to a connected agent; exit clears them and pushes the resume.

Toggling maintenance is a device command, open to every member of the device's
tenant. The count of devices currently in maintenance is one field of the
fleet summary below. The four maintenance fields
(`maintenance_on`/`_since`/`_by`/`_reason`) are present on the device DTO only
while a device is in maintenance. The canonical request/response shapes are in
[`api/openapi.yaml`](../../api/openapi.yaml).

### Customers and the fleet filter

A tenant is the wall the database enforces; an organization is one customer
inside it, and every device belongs to exactly one. A technician sees every
customer in their tenant, so the reads that answer with a set of devices — the
device list and the fleet summary — accept an `organization_id` and narrow to it,
returning the whole tenant when none is given. The rule is enforced against the
specification rather than a hand-kept list: an operation whose 200 response is a
set of devices or a rollup over one must declare the parameter, so a fleet read
added later without it fails the suite.

Customer names are unique within a tenant, not globally. Retiring a customer
keeps its devices and its history and takes it out of the working set; deleting
one takes its devices with it, and a tenant's last customer cannot be deleted.
Each customer carries `is_default`, true for the one a machine or site naming no
customer joins, so a script minting a token for it finds it in the list.

An enrollment token names the customer its machines join, `organization_id`, and
may name one of that customer's sites, `site_id`. Creating one answers `400` for
a token with no customer, a customer outside the caller's tenant, or a site of
another customer. A machine lands in the token's customer and site at its first
sign-in.

### Sites

A site is a location or department inside one customer, and it is the level
below the customer that a device is filed into. `PATCH /api/v1/devices/{id}`
files a device into one; the all-zeros UUID unfiles it. A site must belong to the
device's own customer — the request is refused otherwise, rather than storing a
machine under another customer's office — and moving a device to a different
customer unfiles it in the same operation. Deleting a site leaves its devices
with their customer, unfiled. Site names are unique within their customer, so two
customers may each have a "Head Office".

`GET /api/v1/devices?without_site=true` lists the devices filed under no site, and
narrows together with `organization_id`. Asking for one site and for no site at
once (`site_id` with `without_site`) answers `400`.

### Device list

`GET /api/v1/devices` answers a `DevicePage`: `items` in hostname order, and
`next_cursor` while more follow. The list is paged by position, as the
investigation queue is, so a device that signs in between two reads neither
repeats nor skips another.

- `q` keeps the devices whose hostname or operating system holds it, ignoring
  case; `status`, `maintenance` and `health` keep the devices in that state. They
  narrow together with the customer and site.
- `health` reads the tenant's shared anomaly reading, the one the device cards'
  badges read; `unknown` keeps the devices with no reading.
- A first page carries `total`, the devices every parameter matches, and
  `scope_total`, the devices of the picked customer and site.
- `limit` defaults to `DefaultPageSize` and is held at or under `MaxPageSize`
  ([`list_page.go`](../../server/internal/device/list_page.go)). A `cursor` that
  names no position answers `400`.
- Every combination reads one fixed statement, and a first page one count
  statement, in
  [`postgres_device_list.go`](../../server/internal/device/postgres_device_list.go).

### Fleet summary

`GET /api/v1/devices/summary` answers the dashboard with a fixed-size rollup of
the caller's tenant: `total`, `online`, `offline`, `maintenance`, and a
`health` object counting devices per edge-health band
(`anomalous`/`watch`/`healthy`/`unknown`). It costs one aggregate row in
Postgres and one instant query in VictoriaMetrics, so both the work and the
payload are the same for a fleet of one and a fleet of ten thousand — the
dashboard never downloads the device table to count it.

It is tenant-scoped for every caller, administrators included, so the
tiles and the health bands always describe one device set and `unknown` is
exact. With telemetry unconfigured or its query failing, the status counts are
still returned and every device lands in `unknown`; the endpoint does not fail.

### Investigations

An incident is the room a customer's alerts are investigated in; grouping, the
queue and the lifecycle are in
[Investigations](../product/Investigations.md). Reading
the queue, moving an incident, assigning it and commenting on it are operational
work on the tenant's own resources, so **tenant membership is the whole gate**,
the same rule device commands follow ([ADR-064](../adr/ADR-064-tenancy.md)).
`organization_id` narrows to the customer on screen; an incident outside it
answers exactly as one that does not exist, so neither the tenant wall nor the
customer narrowing is discoverable by probing ids. Rule bindings and rollout are
configuration and stay admin-gated.

The queue is **paged by cursor, not by offset**. A triage queue is read while it
is being written to: an alert lands, an incident's last activity moves, and under
an offset every row behind it shifts by one — so the first row of the next page
is one nobody ever sees, silently. `next_cursor` names where a page ended and is
opaque; pass it back as `cursor`. A page that reached the end of the queue
carries none.

Evidence is a call of its own. It is tens of kilobytes per alert and one
incident folds hundreds of them, so neither the queue nor the incident detail
carries it — the detail says which alerts have evidence and what fetching one
costs, and
`GET /api/v1/investigations/{id}/alerts/{alertId}/evidence` returns the decoded
structure. The stored blob is DEFLATE around MessagePack under a codec named on
the row, so a build that cannot read one answers `422` rather than handing back
bytes. Log lines inside it were redacted on the machine before they were sent
([ADR-046](../adr/ADR-046-logs-stay-on-the-machine.md)); this path returns the
stored structure unchanged.

Every incident carries `scope_name`, the name of the host, site or customer its
`scope_key` points at, and each folded alert carries `hostname`; either is `null`
once that record is removed, and the console says so rather than showing an id.
The detail carries `people`, display names by user id for the holder, every actor
and every assignee its history names. The names are looked up in the same scoped
transaction as the rows they sit beside, each lookup naming the tenant itself
because the administrator flag widens the row policy
([`queue.go`](../../server/internal/alerts/queue.go),
[`room.go`](../../server/internal/alerts/room.go)); a user of another tenant is
never named, and no email address is returned. A name is looked up per returned
row, so the queue's indexed read keeps the shape it is paged on.

In evidence, `processes[].cpu` is the process's share of the whole host's
processors, 0–100, and `null` where the agent could not measure it; `mem` is
resident memory in bytes.

The device page's strip, `GET /api/v1/devices/{id}/incidents`, is the same queue
read narrowed to the incidents holding an alert that machine raised — including
the customer-wide ones where it is one of forty machines.

### Rules

`GET /api/v1/rules` answers with the curated pack this build ships beside, per
rule, how far it has rolled out and how much of the estate it is watching. The
response carries the four coverage states — `active`, `throttled`, `unsupported`,
`unknown` — which always add up to `fleet_size`, so a rule with a standing blind
spot says so instead of reading as healthy. What each state means is in
[Alerts and Rules](../product/Alerts-and-Rules.md#threshold-alerts).

It is a read and only a read. Rule definitions are compiled into the server and
cost-bounded in CI before they can reach a machine, so the response carries what
a rule watches and the parameters it declares tunable — never the predicate
grammar, which would imply an authoring surface this product does not have.

### Intel AMT

Intel AMT is a property of a managed device, not a separate collection. A device
DTO carries an `amt` object when its hardware supports AMT or an AMT connection
is linked to it: `available` (the agent's Management Engine reading), plus
`status` and `uuid` once a CIRA connection has dialled in. Reading a device is
therefore all the UI needs — there is no AMT list to join against.

The join key is the host's SMBIOS system UUID, which the AMT firmware presents
as its CIRA identity. The server stores it on the hardware row to resolve which
device — and which tenant — a CIRA connection belongs to, and never
returns it in any response. AMT hardware attributes (`amt_available`,
`amt_version`, `amt_model`, `amt_firmware`) live on the
`GET /api/v1/devices/{id}/hardware` payload. See
[ADR-061](../adr/ADR-061-intel-amt.md).

## Rate limiting

All API endpoints are rate limited:

| Scope | Counted under | Rate | Burst |
|-------|---------------|------|-------|
| Global | The account a valid bearer token names, or the console session a genuine cookie names; the address otherwise | 100 req/s | 200 |
| Auth (every `/auth/` path) | The address | 10 req/s | 20 |

Requests exceeding the limit receive `429 Too Many Requests`. A 30-second request timeout applies to all API routes (WebSocket routes are excluded).

While machines wait in the sign-in line, a signed-in request waits for one of a
few places sized by the processor share
([`console_line.go`](../../server/internal/api/console_line.go)); public routes,
the machine's enrolment among them, never wait. A request still waiting as its
timeout nears receives `503 Service Unavailable` with `Retry-After`. See
[ADR-131](../adr/ADR-131-sign-in-line.md).

The address a request is counted under is its peer's, unless the peer is one of
the proxies the deployment names — then it is the last entry of that request's
`X-Forwarded-For`. See
[ADR-116](../adr/ADR-116-forwarded-addresses.md).

## Authentication

Protected endpoints take either of two credentials, the OpenAPI `bearerAuth` and
`cookieAuth` schemes; "JWT" in the tables above means either.

- **The console** signs in through `/api/v1/auth/session`, which sets the
  `og_session` cookie — `HttpOnly`, `Secure` when the request reached the server
  over TLS, `SameSite=Strict` — and returns a forged-request value in the body,
  never in a cookie. Every request that changes something sends that value in
  `X-CSRF-Token`, or is refused with `403`. The server keeps the session row and
  signs the console out after 30 minutes idle or 8 hours in all, and sign-out
  deletes the row ([`session_cookie.go`](../../server/internal/api/session_cookie.go),
  [`console_session.go`](../../server/internal/auth/console_session.go)).
- **Scripts, load runs and the agent side of the relay** send a JWT in the
  `Authorization` header, obtained via `/api/v1/auth/login` or
  `/api/v1/auth/register`, and need no forged-request value:

  ```
  Authorization: Bearer <token>
  ```

Both name the user and the active tenant. JWT claims include `uid` (user ID),
`email`, `admin` (boolean), and `tenant` (active tenant ID); the server uses the
tenant to scope repository transactions and RLS policies. The relay WebSocket
takes the cookie or the bearer header, never a credential in its address
([System Architecture](System-Architecture.md#the-relay)).

## Error format

All errors return a JSON object with an `error` field:

```json
{"error": "descriptive error message"}
```
