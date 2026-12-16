package dbtx

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
)

// ErrTenantRequired is returned when a tenant-scoped query runs without scope.
var ErrTenantRequired = errors.New("tenant scope required")

// Scoped runs fn inside a transaction with tenant RLS GUCs set locally.
func Scoped(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tenant, ok := TenantFromContext(ctx)
	if !ok {
		return ErrTenantRequired
	}
	return Within(ctx, db, func() error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin tenant tx: %w", err)
		}
		defer tx.Rollback()

		if err := SetLocal(ctx, tx, tenant); err != nil {
			return err
		}
		if err := fn(tx); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit tenant tx: %w", err)
		}
		return nil
	})
}

// SetLocalStatement sets the tenant GUCs for the transaction it runs in, from SetLocalArgs.
const SetLocalStatement = `SELECT set_config('app.current_tenant', $1, true), set_config('app.is_admin', $2, true)`

// SetLocalArgs are SetLocalStatement's arguments for tenant.
func SetLocalArgs(tenant Tenant) []any {
	return []any{tenant.TenantID.String(), strconv.FormatBool(tenant.IsAdmin)}
}

// SetLocal sets tenant GUCs for the lifetime of tx.
func SetLocal(ctx context.Context, tx *sql.Tx, tenant Tenant) error {
	if _, err := tx.ExecContext(ctx, SetLocalStatement, SetLocalArgs(tenant)...); err != nil {
		return fmt.Errorf("set tenant scope: %w", err)
	}
	return nil
}
