---
number: 132
title: The device list is read in pages by position
---

# ADR-132 — The device list is read in pages by position

## Context

A technician's device grid asked the server for every machine of the picked
customer and site, and asked again every 15 s while it was open. The server read
the whole site, converted every row and wrote it out, and the browser searched and
filtered what came back. On the workstation kit, with a 0.22-processor server shaped
like the N2 runner and 4,000 machines walking back, one list read took 1.7 s at the
median and 7.0 s at the slowest 5%, against limits of 100 ms and 300 ms, and the
command journey beside it read 5.7 s and 14.1 s. A site of about 670 machines cost
the server per row: scanning 18.5%, writing JSON 12.4%, reading capabilities 5.7%.

## Decision

**The list answers one page in hostname order, and a marker for the next.**
`GET /api/v1/devices` answers a `DevicePage`: `items`, and `next_cursor` while more
follow ([API Reference](../architecture/API-Reference.md#device-list)). The marker
names the last row's hostname and machine number, and the next page starts after
that pair, so a machine that signs in between two reads neither repeats nor skips
another. An offset would. The investigation queue pages the same way
([ADR-077](ADR-077-investigations.md)), and Breeze RMM settled on it for its own
device list. A page holds `DefaultPageSize` machines unless the request asks for
fewer or more, up to `MaxPageSize`
([`list_page.go`](../../server/internal/device/list_page.go)).

**The server searches and filters.** `q` keeps the machines whose hostname or
operating system holds the text, ignoring case, as the grid's own search did.
`status`, `maintenance` and `health` keep the machines in that state, so a dashboard
tile's link reads only its band. `health` reads the tenant's shared anomaly reading,
the one every card's badge reads, and pages within the machines in that band; a
reading that fails leaves every machine unknown, as the dashboard counts it.

**One fixed statement reads every combination.** Each filter is an optional
parameter of one statement, and a first page reads one count statement beside it,
both holding the tenant clause
([`postgres_device_list.go`](../../server/internal/device/postgres_device_list.go)).
The count carries the machines every parameter keeps and the machines of the
customer and site, so the search bar keeps "N of M". An index on tenant, hostname and
machine number serves the order and the marker
([`026_devices_by_hostname`](../../server/internal/db/migrations/026_devices_by_hostname.up.sql)).

**The grid reads on as the reader scrolls.** It holds the pages read so far, reads
the next one near the end of what it holds, and starts again from the first page on
a new search, filter, site or customer. Its refresh reads again the pages it holds,
from the first, so a grid nobody scrolled reads one page
([`device-store.ts`](../../web/src/features/devices/state/device-store.ts)). The host
pickers of rules and investigations read every page once, since they are opened by
hand and never refreshed.

**Upgrade all agents asks the server to choose.** The console sends each build the
server holds with no machine numbers, and the server pushes it to the tenant's
connected machines not on it, so the button needs no full list in the browser.

## Consequences

- On the same kit, base and change built from one commit, 4,000 machines catching up:

  | | Before | After | Limit |
  |---|---|---|---|
  | Device list, median / slowest 5% | 1,704 / 7,000 ms | 13 / 397 ms | 100 / 300 ms |
  | Command, median / slowest 5% | 5,699 / 14,098 ms | 17 / 507 ms | 100 / 1,000 ms |
  | The list's share of the server's processor | 35-41% | 6-10% | |
  | Time spent waiting for a database connection | 231,471 s | 3,420 s | |

- The list's slowest 5% stays over its limit. Reading one device's page takes 297 ms
  at its slowest 5% in the same run, and a list read averages 75 ms in the database
  against that page's 47 ms, so most of what remains is shared by every request the
  server answers at a quarter processor.
- An enrolling wave of the spike holds the database at its processor limit, and the
  list reads 2,313 ms at the median and 22,877 ms at its slowest 5% during the wave,
  as it did before. The spike leg installs its fleet first
  ([ADR-101](ADR-101-load-profiles-and-limits.md)).
- Every reader of the list reads `items`: the console, k6, the network drill, CD's
  staging wait, the e2e stack and the acceptance tier.
- A list read costs a page however large the customer is; reading a whole fleet costs
  one request per page.
