# Fleet and Devices

- [Screens](#screens)
- [Dashboard](#dashboard)
- [Selecting a customer](#selecting-a-customer)
- [Finding a device](#finding-a-device)
- [The device detail page](#the-device-detail-page)
  - [Actions](#actions)
  - [Identity in use on two machines](#identity-in-use-on-two-machines)
- [Online, offline and last seen](#online-offline-and-last-seen)
- [Inventory](#inventory)
- [Browser notifications](#browser-notifications)
- [Console behaviour](#console-behaviour)
- [Related](#related)

The fleet views answer the questions a technician asks first: what machines does
this customer have, which of them are up, what is each one made of, and what is
wrong with it right now.

## Screens

| Screen | Path | What it is for |
|---|---|---|
| Dashboard | `/` | Fleet counts and health for the selected customer, each tile a link into a filtered device list |
| Device list | `/devices` | Every device, searchable and filterable, with a site sidebar |
| Device detail | `/devices/:id` | One machine: status, incidents, telemetry, inventory, logs and the actions you can take on it |

## Dashboard

Four counts across the top — **Total devices**, **Online**, **Offline** and
**In maintenance** — and a **Fleet health** breakdown underneath. Every tile is
a link that opens the device list already filtered:

| Tile | Opens |
|---|---|
| Total devices | `/devices` |
| Online | `/devices?status=online` |
| Offline | `/devices?status=offline` |
| In maintenance | `/devices?maintenance=true` |
| A fleet-health band | `/devices?health=<band>` |

Fleet health groups devices by the anomaly rate each one reported about itself:

| Band | Meaning |
|---|---|
| **Healthy** | The device's own readings are behaving normally |
| **Watch** | Some readings are breaking pattern |
| **Anomalous** | A large share of readings are breaking pattern |
| **No data** | The device has reported no telemetry — offline, new, or in maintenance |

The bands are coarse on purpose. They tell you where to look; they are not an
alerting signal. What raises alerts is in [Alerts and Rules](./Alerts-and-Rules.md).

> **Note:** Every dashboard tile reads one fixed-size response, so the page costs
> the same whether the fleet is ten machines or ten thousand.

## Selecting a customer

The customer picker in the navigation bar narrows every fleet view to one
customer, or opens it up to the whole tenant.

- The choice applies to the dashboard tiles and the device list at once, so the
  two never describe different sets of machines.
- It survives a page reload, because a technician works one customer at a time
  for long stretches.
- Deleting or retiring a customer clears the selection rather than leaving the
  fleet looking empty.

## Finding a device

- **Search** — narrow the list to devices whose hostname or operating system
  holds the typed text, ignoring case. The server runs the search over the whole
  customer, so a match on a device not yet scrolled to still shows, and the bar
  shows how many devices match out of how many the customer and site hold.
- **Site sidebar** — narrow to one site within the selected customer, or pick
  **Not Assigned** for the devices filed under no site. Not Assigned appears once
  the customer has a site, for everyone; an administrator can also drop a device
  card on it to take the device out of its site.
- **URL filters** — `status`, `health` and `maintenance` are query parameters, so
  a filtered view can be bookmarked or pasted to a colleague. The server applies
  them, with the search, before the list is sent.
- **Show All Devices** — beside *Add Device*, clears the picked site (or Not
  Assigned), the URL filter and the search text in one step. It is greyed out
  while the list already shows every device.

The picked site stays picked when the reader comes back to the list from another
page, and choosing another customer drops it — a site belongs to one customer, so *Front Desk* picked under Acme
Dental gives way to all of Bright Law's devices rather than an empty grid.

The list loads a page of devices at a time in hostname order
([`DefaultPageSize`](../../server/internal/device/list_page.go)), and the next page
as the reader scrolls near the end. While the page is open it reads again the
devices already loaded
([`DEVICE_LIST_POLL_MS`](../../web/src/features/devices/DeviceList.tsx)), so a grid
nobody scrolled costs one page however large the customer is.

Each device card carries a status badge, a health badge, a maintenance badge when
the machine is in maintenance, and a hint of the machine's discovered footprint
(how many services and containers it is running).

## The device detail page

| Section | What it shows |
|---|---|
| Header | Hostname, online status, health, AMT and maintenance badges, and **Session open — <name>, since <time>** while a technician holds the machine |
| Incident strip | The open incidents this machine is caught up in, each a link into its room |
| Telemetry | Anomaly rate and per-family metric charts over a chosen window — see [Device Health](./Device-Health.md) |
| System logs | On-demand pull of the machine's own log — see [Endpoint Logs](./Endpoint-Logs.md) |
| Inventory | Hardware, and the discovered footprint: listening ports, services, database engines, containers and packages |
| Active sessions | Who holds the machine's session and since when |
| Maintenance | Enter or leave maintenance mode, with a reason |
| AMT power actions | Out-of-band power control, when the hardware supports it — see [Intel AMT](./Intel-AMT.md) |

### Actions

| Action | Who can do it | Notes |
|---|---|---|
| Open a session | Any tenant member, while nobody else holds the machine | Opens the session in a tab of its own — see [Remote Sessions](./Remote-Sessions.md) |
| End someone's session | Administrator, or the technician who holds it | Asks first; the holder's tab reads "Ended by <name>" |
| Restart the agent | Any tenant member | The service restarts and reconnects; the device stays enrolled |
| Upgrade the agent | Administrator | Offered when a newer build matches the machine's OS and architecture — see [Agent Updates](./Agent-Updates.md) |
| Enter or leave maintenance | Any tenant member | Quiets detection during planned host work |
| File into a site | Administrator | The site must belong to the device's own customer |
| Move to another customer | Administrator | Clears the site filing in the same step, so a machine never arrives at a customer filed under a site that customer does not have |
| Delete the device | Administrator | An irreversible erasure, behind a confirm step — see [Data Erasure](./Data-Erasure.md) |

### Identity in use on two machines

One device is one identity. When a second machine connects with the identity of
one already online — a cloned virtual machine, a restored snapshot, a disk image
copied onto new hardware — the newer connection takes the device and the older
is disconnected. If the older machine was still alive, the device page shows,
for a day after it was last seen:

> This identity is in use on two machines (*address A* and *address B*).
> Reinstall one of them with --fresh.

The device list keeps one row, which flickers between the two machines until one
of them is reinstalled with `--fresh`
([Agent Deployment](./Agent-Deployment.md#cloned-machines-and-templates)). A
machine that merely reconnected after a crash or a network change raises no
warning.

## Online, offline and last seen

- A machine shows **online** the moment it connects and **offline** the moment it
  disconnects, with its last-seen time set to when it left.
- While a machine stays connected, its last-seen time is refreshed every five
  minutes, so a connected machine's last-seen is at most five minutes old.
- If a disconnect could not be recorded — the database was briefly out of reach —
  the next five-minute pass marks the machine offline. A machine that connects
  during that pass is left online.
- A failure to record status never drops a machine's connection or a remote
  session running on it.
- When a whole fleet comes back at once — after a release restarts the server, or
  an office's internet returns — machines sign in a few at a time and the rest wait
  connected, each customer's machines taking turns, so a small customer is not held
  behind a large one. A machine that arrives when about half a minute of sign-ins is
  already waiting is told to come back after a random wait of up to half a minute,
  and its agent dials again then.
- While machines wait to sign in, the returning fleet goes first: the console's
  pages run a few at a time and load more slowly, and a page still waiting when its
  request runs out of time is answered "machines are signing in; try again shortly"
  with a few seconds to wait. Once every machine is in, the console runs as usual.

## Inventory

The agent collects the machine's hardware, what it is listening on, and what it
is running; the device page reads it back and sorts it.

| Group | Contents |
|---|---|
| Hardware | CPU, memory, disks, network interfaces, firmware, and whether Intel AMT is present |
| Listening ports | Open TCP and UDP ports and the process behind each |
| Services | Installed and running system services |
| Database engines | Database software detected on the host |
| Containers | Container runtimes and running containers |
| Packages | Installed software packages |

A group whose tool stops answering on the machine, such as the container list
behind a stuck Docker service, reads empty until the tool answers again; the
rest of the inventory keeps updating.

The agent looks over the machine every half hour and sends its software list only
when something changed since the list the server last stored, so a reboot, a crash
or an agent update with nothing changed sends nothing. After a change that touches
the whole fleet, such as a patch run, the server takes the changed lists a few at a
time: a machine's new list can arrive minutes after the change, while its live
readings, alerts and remote sessions carry on as usual. A machine whose list the
server does not hold is asked for it when it next connects.

The tables that hold these, their retention and their tenancy rules are in
[Database](../architecture/Database.md#device-hardware); the endpoints are in
[API Reference](../architecture/API-Reference.md#device-inventory).

## Browser notifications

A technician who grants the browser permission is told about four events:

| Event | Fires when |
|---|---|
| `device_online` | A machine reconnects |
| `device_offline` | A machine stops reporting |
| `session_started` | A remote session opens |
| `session_ended` | A remote session closes |

That is the whole set — **alerts never travel this way**. An alert opens or joins
an incident and is worked from the triage queue in
[Investigations](./Investigations.md).

Push delivery itself — the signing keys and the service worker that handles a push
and its click-through — is in [System Architecture](../architecture/System-Architecture.md#notifications).

## Console behaviour

- **Breadcrumbs** on every page show where you are and let you climb back.
- **Toasts** confirm that an action succeeded or failed, and are announced to
  screen readers.
- **Crash recovery** — a render failure shows a recovery panel rather than a
  blank page.
- **Pages load on demand**, so the console starts fast and a rarely used screen
  costs nothing until it is opened.

## Related

- [Remote Sessions](./Remote-Sessions.md) — taking a machine over
- [Device Health](./Device-Health.md) — what the readings mean
- [Tenancy and Access](./Tenancy-and-Access.md) — who may see which machines
- [Agent Deployment](./Agent-Deployment.md) — getting a machine into the fleet
