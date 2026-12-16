package inventory

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/volchanskyi/opengate/server/internal/dbtx"
)

const (
	// defaultInventoryLimit bounds a read with a non-positive limit, above the agent's caps.
	defaultInventoryLimit = 10000
	// maxInventoryFieldLen caps every persisted text field. Legitimate inventory
	// labels are short; a longer value is truncated as defense-in-depth.
	maxInventoryFieldLen = 256
	// redactedField replaces a field carrying control characters, which signal smuggled content.
	redactedField = "[redacted]"
)

// PostgresInventoryRepository stores Edge Sentinel discovery inventory in the
// tenant-scoped device_inventory RLS table.
type PostgresInventoryRepository struct {
	db *sql.DB
}

// NewPostgresInventoryRepository returns a Postgres-backed inventory repository.
func NewPostgresInventoryRepository(db *sql.DB) *PostgresInventoryRepository {
	return &PostgresInventoryRepository{db: db}
}

// Replace implements Repository, streaming the report's rows to the database through COPY a
// few at a time, so the server holds one row of a report at once.
func (r *PostgresInventoryRepository) Replace(ctx context.Context, deviceID uuid.UUID, ts time.Time, components []Component) error {
	tenant, ok := dbtx.TenantFromContext(ctx)
	if !ok {
		return dbtx.ErrTenantRequired
	}
	if len(components) == 0 {
		return nil
	}
	if ts.IsZero() {
		ts = time.Now()
	}
	ts = ts.UTC()
	return dbtx.Within(ctx, r.db, func() error {
		conn, err := r.db.Conn(ctx)
		if err != nil {
			return fmt.Errorf("take an inventory connection: %w", err)
		}
		defer conn.Close()
		return conn.Raw(func(driverConn any) error {
			pgxConn, ok := driverConn.(*stdlib.Conn)
			if !ok {
				return fmt.Errorf("inventory store: a %T connection holds no COPY", driverConn)
			}
			return pgx.BeginFunc(ctx, pgxConn.Conn(), func(tx pgx.Tx) error {
				return loadInventory(ctx, tx, tenant, deviceID, ts, components)
			})
		})
	})
}

// loadInventory copies the report into the connection's incoming table, merges it into the
// device's inventory and prunes what the report left out, in tx.
func loadInventory(ctx context.Context, tx pgx.Tx, tenant dbtx.Tenant, deviceID uuid.UUID, ts time.Time, components []Component) error {
	if _, err := tx.Exec(ctx, dbtx.SetLocalStatement, dbtx.SetLocalArgs(tenant)...); err != nil {
		return fmt.Errorf("set tenant scope: %w", err)
	}
	if _, err := tx.Exec(ctx, incomingInventoryTable); err != nil {
		return fmt.Errorf("open the incoming inventory table: %w", err)
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{incomingInventoryName}, incomingInventoryColumns,
		&inventorySource{components: components}); err != nil {
		return fmt.Errorf("copy inventory components: %w", err)
	}
	if _, err := tx.Exec(ctx, mergeInventoryStatement, tenant.TenantID, deviceID, ts); err != nil {
		return fmt.Errorf("merge inventory components: %w", err)
	}
	// Prune components absent from this scan so the stored rows always equal
	// the device's latest footprint (bounded by the agent's per-category caps).
	if _, err := tx.Exec(ctx,
		`DELETE FROM device_inventory
		 WHERE tenant_id = current_setting('app.current_tenant')::uuid AND device_id = $1 AND last_seen < $2`,
		deviceID, ts); err != nil {
		return fmt.Errorf("prune stale inventory: %w", err)
	}
	return nil
}

// incomingInventoryName is the table a report is copied into before it is merged.
const incomingInventoryName = "inventory_incoming"

// incomingInventoryTable lasts as long as its connection and empties at every commit; ord is a
// row's place in its report.
const incomingInventoryTable = `CREATE TEMP TABLE IF NOT EXISTS inventory_incoming
	   (ord bigint, kind text, name text, version text, port int, proto text, state text, runtime text,
	    image text)
	 ON COMMIT DELETE ROWS`

// incomingInventoryColumns are the incoming table's columns in inventorySource's order.
var incomingInventoryColumns = []string{"ord", "kind", "name", "version", "port", "proto", "state", "runtime", "image"}

// mergeInventoryStatement writes the incoming rows into the device's inventory in one statement,
// the last row a report names under each key standing, since one statement updates a row once.
const mergeInventoryStatement = `INSERT INTO device_inventory
	   (tenant_id, device_id, kind, name, version, port, proto, state, runtime, image, first_seen, last_seen)
	 SELECT $1, $2, kind, name, version, port, proto, state, runtime, image, $3, $3
	   FROM (SELECT DISTINCT ON (kind, name, port, proto) *
	           FROM inventory_incoming
	          ORDER BY kind, name, port, proto, ord DESC) AS latest
	 ON CONFLICT (tenant_id, device_id, kind, name, port, proto) DO UPDATE SET
	   version   = EXCLUDED.version,
	   state     = EXCLUDED.state,
	   runtime   = EXCLUDED.runtime,
	   image     = EXCLUDED.image,
	   last_seen = EXCLUDED.last_seen`

// inventorySource hands COPY the report's components of an accepted kind one at a time,
// sanitized, in one reused set of values.
type inventorySource struct {
	components []Component
	// at is the component Values reads, and next the one Next examines first.
	at, next int
	values   [9]any
}

// Next moves to the next component of an accepted kind, reporting whether there is one.
func (s *inventorySource) Next() bool {
	for s.next < len(s.components) {
		s.at = s.next
		s.next++
		if validKind(s.components[s.at].Kind) {
			return true
		}
	}
	return false
}

// Values is the current component in incomingInventoryColumns' order.
func (s *inventorySource) Values() ([]any, error) {
	c := s.components[s.at]
	s.values = [9]any{int64(s.at), c.Kind, sanitizeInventoryText(c.Name), sanitizeInventoryText(c.Version),
		int32(c.Port), sanitizeInventoryText(c.Proto), sanitizeInventoryText(c.State),
		sanitizeInventoryText(c.Runtime), sanitizeInventoryText(c.Image)}
	return s.values[:], nil
}

// Err reports nothing, since the report is already in memory.
func (s *inventorySource) Err() error { return nil }

// ListForDevice implements Repository.
func (r *PostgresInventoryRepository) ListForDevice(ctx context.Context, deviceID uuid.UUID, limit int) ([]Component, error) {
	if limit <= 0 {
		limit = defaultInventoryLimit
	}
	var out []Component
	err := dbtx.Scoped(ctx, r.db, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx,
			`SELECT kind, name, version, port, proto, state, runtime, image, first_seen, last_seen
			 FROM device_inventory
			 WHERE tenant_id = current_setting('app.current_tenant')::uuid AND device_id = $1
			 ORDER BY kind ASC, name ASC, port ASC
			 LIMIT $2`,
			deviceID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var c Component
			var port int
			if err := rows.Scan(&c.Kind, &c.Name, &c.Version, &port, &c.Proto, &c.State, &c.Runtime, &c.Image, &c.FirstSeen, &c.LastSeen); err != nil {
				return err
			}
			c.Port = clampPort(port)
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

// validKind reports whether kind is an accepted component kind, so a bad row is skipped before
// the CHECK constraint fails the batch.
func validKind(kind string) bool {
	switch kind {
	case KindPort, KindService, KindDBEngine, KindContainer, KindPackage:
		return true
	default:
		return false
	}
}

// sanitizeInventoryText trims, redacts control-character values, and caps the length of a
// persisted inventory field.
func sanitizeInventoryText(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return redactedField
	}
	if len(s) > maxInventoryFieldLen {
		s = s[:maxInventoryFieldLen]
	}
	return s
}

// clampPort narrows a DB integer into the uint16 port range, treating any value
// outside [0, 65535] as 0.
func clampPort(v int) uint16 {
	if v < 0 || v > 65535 {
		return 0
	}
	return uint16(v)
}
