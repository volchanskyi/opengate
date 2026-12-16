---
number: 14
title: PostgreSQL is the database
---

# ADR-014 — PostgreSQL is the database

## Context

The server stores tenants, devices, sessions, alerts and audit records, and
several of those tables are written concurrently by the API and by the agent
control path.

## Decision

**PostgreSQL 17, reached through `jackc/pgx/v5/stdlib` over `database/sql`.**
The driver is registered once; the rest of the server uses the standard
interface, so no repository depends on a PostgreSQL-specific type.

**Native column types throughout** — `TIMESTAMPTZ`, `UUID`, `JSONB`, `BOOLEAN`,
`BIGINT`. Application code no longer parses strings into times or identifiers.

**In-cluster, as a StatefulSet in the application chart**
([`postgres-statefulset.yaml`](../../deploy/helm/opengate/templates/postgres-statefulset.yaml)),
rather than a managed service. Storage is sized by
[ADR-035](ADR-035-block-volume-budget.md).

**Measured by `postgres_exporter` in a pod of its own beside each database**
([`postgres-exporter.yaml`](../../deploy/helm/opengate/templates/postgres-exporter.yaml)),
scraped into VictoriaMetrics alongside the server's own series. It reads the
database in its own namespace with the credentials that database is given, and
its readings carry that namespace, so production and staging are each measured
under their own name. A single exporter in the monitoring namespace would watch
one database, label its readings as the monitoring stack's, and need a copy of
the production database password kept outside the deploy. It is not a second
program in the database's pod, because a pod is ready only while every program
in it is: an exporter that crashed, hung or was killed for memory would take the
database out of its Service, and the server could open no new connection until
it came back. The postmaster collector is on, which publishes the database's
start time.

## Consequences

Migrations run with `golang-migrate` and are verified after every deploy.

The server keeps part of its connection pool for technicians: work that is not a
signed-in technician's request — machines signing in, enrolling, catching up,
and the timer jobs — takes a place before a connection, and there are as many
places as connections less the ones kept
([`places.go`](../../server/internal/dbtx/places.go)). A customer's rollout can
take every connection the server has, which leaves a technician's device list
waiting behind it for seconds; the kept connections give a console request one
however busy the fleet keeps the rest.

Connection-pool occupancy is published, because a slow query and a query waiting
for a connection look identical until the pool says which it was. Each database
logs a slow statement and a lock wait that outlasts the deadlock check, at the
thresholds
[`postgres-statefulset.yaml`](../../deploy/helm/opengate/templates/postgres-statefulset.yaml)
sets, so a slow query that held a connection names what it waited on:
a query over a handful of rows takes that long only while it waits. Heroku logs
past two seconds by default, and PostgreSQL 19 turns lock-wait logging on by
default.
