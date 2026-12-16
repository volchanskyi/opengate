package updater

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
	"github.com/volchanskyi/opengate/server/internal/dbtx"
)

// ErrNotFound is returned by SetStatus, Delete, GetByToken and the use methods
// when the target record does not exist.
var ErrNotFound = errors.New("not found")

// PostgresDeviceUpdates implements [DeviceUpdateRepository] against PostgreSQL.
type PostgresDeviceUpdates struct {
	db *sql.DB
}

// NewPostgresDeviceUpdates returns a Postgres-backed DeviceUpdateRepository.
// The db package owns the device_updates schema and migrations.
func NewPostgresDeviceUpdates(db *sql.DB) *PostgresDeviceUpdates {
	return &PostgresDeviceUpdates{db: db}
}

func (p *PostgresDeviceUpdates) Create(ctx context.Context, du *DeviceUpdate) error {
	tenant, ok := dbtx.TenantFromContext(ctx)
	if !ok {
		return dbtx.ErrTenantRequired
	}
	return dbtx.Scoped(ctx, p.db, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx,
			`INSERT INTO device_updates (tenant_id, device_id, version, status, error, pushed_at)
			 VALUES ($1, $2, $3, $4, $5, NOW()) RETURNING id`,
			tenant.TenantID, du.DeviceID, du.Version, string(du.Status), du.Error).Scan(&du.ID)
	})
}

func (p *PostgresDeviceUpdates) SetStatus(ctx context.Context, deviceID uuid.UUID, version string, status Status, errMsg string) error {
	return dbtx.Scoped(ctx, p.db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`UPDATE device_updates SET status = $1, error = $2, acked_at = NOW()
			 WHERE tenant_id = current_setting('app.current_tenant')::uuid AND device_id = $3 AND version = $4`,
			string(status), errMsg, deviceID, version)
		return execAffected(res, err)
	})
}

func (p *PostgresDeviceUpdates) ListByVersion(ctx context.Context, version string) ([]*DeviceUpdate, error) {
	var updates []*DeviceUpdate
	err := dbtx.Scoped(ctx, p.db, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx,
			`SELECT id, device_id, version, status, error, pushed_at, acked_at
			 FROM device_updates
			 WHERE tenant_id = current_setting('app.current_tenant')::uuid AND version = $1
			 ORDER BY pushed_at DESC`,
			version)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var du DeviceUpdate
			var ackedAt sql.NullTime
			if err := rows.Scan(&du.ID, &du.DeviceID, &du.Version, &du.Status, &du.Error, &du.PushedAt, &ackedAt); err != nil {
				return err
			}
			if ackedAt.Valid {
				t := ackedAt.Time
				du.AckedAt = &t
			}
			updates = append(updates, &du)
		}
		return rows.Err()
	})
	return updates, err
}

// PostgresEnrollment implements [EnrollmentTokenRepository] against PostgreSQL.
type PostgresEnrollment struct {
	db *sql.DB
}

// NewPostgresEnrollment returns a Postgres-backed EnrollmentTokenRepository.
func NewPostgresEnrollment(db *sql.DB) *PostgresEnrollment {
	return &PostgresEnrollment{db: db}
}

// createEnrollmentSQL reads the customer and its site in the caller's tenant, since a foreign key
// check ignores the tenant policy; a customer or site the tenant does not hold inserts nothing.
const createEnrollmentSQL = `INSERT INTO enrollment_tokens (id, tenant_id, organization_id, site_id, token, label, created_by, max_uses, expires_at, created_at)
			 SELECT $1, o.tenant_id, o.id, s.id, $4, $5, $6, $7, $8, NOW()
			   FROM organizations o
			   LEFT JOIN sites s ON s.id = $3::uuid AND s.organization_id = o.id
			  WHERE o.tenant_id = current_setting('app.current_tenant')::uuid AND o.id = $2
			    AND ($3::uuid IS NULL OR s.id IS NOT NULL)`

func (p *PostgresEnrollment) Create(ctx context.Context, t *EnrollmentToken) error {
	if _, ok := dbtx.TenantFromContext(ctx); !ok {
		return dbtx.ErrTenantRequired
	}
	return dbtx.Scoped(ctx, p.db, func(tx *sql.Tx) error {
		err := execAffected(tx.ExecContext(ctx, createEnrollmentSQL,
			t.ID, t.OrganizationID, nullableSite(t.SiteID), t.Token, t.Label, t.CreatedBy, t.MaxUses,
			t.ExpiresAt.UTC()))
		if errors.Is(err, ErrNotFound) {
			return ErrPlacementNotFound
		}
		return err
	})
}

// nullableSite is the site column's value: NULL for a token that names no site.
func nullableSite(id uuid.UUID) uuid.NullUUID {
	return uuid.NullUUID{UUID: id, Valid: id != uuid.Nil}
}

func (p *PostgresEnrollment) GetByToken(ctx context.Context, token string) (*EnrollmentToken, error) {
	scopeCtx := enrolScope(ctx)
	var t *EnrollmentToken
	err := dbtx.Scoped(scopeCtx, p.db, func(tx *sql.Tx) error {
		var err error
		t, err = scanEnrollment(tx.QueryRowContext(scopeCtx,
			`SELECT t.id, t.token, t.label, t.created_by, t.organization_id, t.site_id, t.max_uses,
			        CASE WHEN t.max_uses > 0
			             THEN (SELECT COUNT(*) FROM enrollment_uses u WHERE u.token_id = t.id)
			             ELSE 0 END,
			        t.expires_at, t.created_at
			 FROM enrollment_tokens t
			 WHERE (t.tenant_id = current_setting('app.current_tenant')::uuid OR current_setting('app.is_admin', true)::boolean)
			   AND t.token = $1`, token))
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return t, err
}

func (p *PostgresEnrollment) List(ctx context.Context, createdBy uuid.UUID) ([]*EnrollmentToken, error) {
	var tokens []*EnrollmentToken
	err := dbtx.Scoped(ctx, p.db, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx,
			`SELECT t.id, t.token, t.label, t.created_by, t.organization_id, t.site_id, t.max_uses,
			        (SELECT COUNT(*) FROM enrollment_uses u WHERE u.token_id = t.id),
			        t.expires_at, t.created_at
			 FROM enrollment_tokens t
			 WHERE t.tenant_id = current_setting('app.current_tenant')::uuid AND t.created_by = $1
			 ORDER BY t.created_at DESC`,
			createdBy)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			t, err := scanEnrollment(rows)
			if err != nil {
				return err
			}
			tokens = append(tokens, t)
		}
		return rows.Err()
	})
	return tokens, err
}

func (p *PostgresEnrollment) Delete(ctx context.Context, id uuid.UUID) error {
	return dbtx.Scoped(ctx, p.db, func(tx *sql.Tx) error {
		return execAffected(tx.ExecContext(ctx,
			`DELETE FROM enrollment_tokens
			 WHERE tenant_id = current_setting('app.current_tenant')::uuid AND id = $1`, id))
	})
}

func (p *PostgresEnrollment) RecordUse(ctx context.Context, tokenID, deviceID uuid.UUID) error {
	scopeCtx := enrolScope(ctx)
	return dbtx.Scoped(scopeCtx, p.db, func(tx *sql.Tx) error {
		return execAffected(tx.ExecContext(scopeCtx,
			`INSERT INTO enrollment_uses (id, tenant_id, token_id, device_id)
			 SELECT $1, t.tenant_id, t.id, $3
			 FROM enrollment_tokens t
			 WHERE (t.tenant_id = current_setting('app.current_tenant')::uuid OR current_setting('app.is_admin', true)::boolean)
			   AND t.id = $2`, uuid.New(), tokenID, deviceID))
	})
}

func (p *PostgresEnrollment) ReserveUse(ctx context.Context, tokenID uuid.UUID) (uuid.UUID, error) {
	scopeCtx := enrolScope(ctx)
	useID := uuid.New()
	err := dbtx.Scoped(scopeCtx, p.db, func(tx *sql.Tx) error {
		// The token's row lock queues enrolments on one token, so each counts the uses before it.
		var tenantID uuid.UUID
		var maxUses int
		err := tx.QueryRowContext(scopeCtx,
			`SELECT tenant_id, max_uses FROM enrollment_tokens
			 WHERE (tenant_id = current_setting('app.current_tenant')::uuid OR current_setting('app.is_admin', true)::boolean)
			   AND id = $1
			 FOR UPDATE`, tokenID).Scan(&tenantID, &maxUses)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var uses int
		if err := tx.QueryRowContext(scopeCtx,
			`SELECT COUNT(*) FROM enrollment_uses WHERE token_id = $1`, tokenID).Scan(&uses); err != nil {
			return err
		}
		if maxUses > 0 && uses >= maxUses {
			return ErrExhausted
		}
		_, err = tx.ExecContext(scopeCtx,
			`INSERT INTO enrollment_uses (id, tenant_id, token_id) VALUES ($1, $2, $3)`,
			useID, tenantID, tokenID)
		return err
	})
	if err != nil {
		return uuid.Nil, err
	}
	return useID, nil
}

func (p *PostgresEnrollment) NameUse(ctx context.Context, useID, deviceID uuid.UUID) error {
	scopeCtx := enrolScope(ctx)
	return dbtx.Scoped(scopeCtx, p.db, func(tx *sql.Tx) error {
		return execAffected(tx.ExecContext(scopeCtx,
			`UPDATE enrollment_uses SET device_id = $2
			 WHERE (tenant_id = current_setting('app.current_tenant')::uuid OR current_setting('app.is_admin', true)::boolean)
			   AND id = $1`, useID, deviceID))
	})
}

func (p *PostgresEnrollment) ReleaseUse(ctx context.Context, useID uuid.UUID) error {
	scopeCtx := enrolScope(ctx)
	return dbtx.Scoped(scopeCtx, p.db, func(tx *sql.Tx) error {
		return execAffected(tx.ExecContext(scopeCtx,
			`DELETE FROM enrollment_uses
			 WHERE (tenant_id = current_setting('app.current_tenant')::uuid OR current_setting('app.is_admin', true)::boolean)
			   AND id = $1`, useID))
	})
}

// enrolScope gives the public enrol path, which carries no tenant, the scope that reads any token.
func enrolScope(ctx context.Context) context.Context {
	if _, ok := dbtx.TenantFromContext(ctx); ok {
		return ctx
	}
	return dbtx.WithDefaultTenant(ctx, true)
}

// --- internal helpers ---

type rowScanner interface {
	Scan(dest ...any) error
}

func scanEnrollment(sc rowScanner) (*EnrollmentToken, error) {
	var (
		t    EnrollmentToken
		site uuid.NullUUID
	)
	if err := sc.Scan(&t.ID, &t.Token, &t.Label, &t.CreatedBy, &t.OrganizationID, &site, &t.MaxUses,
		&t.UseCount, &t.ExpiresAt, &t.CreatedAt); err != nil {
		return nil, err
	}
	t.SiteID = site.UUID
	return &t, nil
}

func execAffected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
