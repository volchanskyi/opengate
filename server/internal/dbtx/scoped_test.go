package dbtx_test

import (
	"context"
	"database/sql"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/volchanskyi/opengate/server/internal/dbtx"
	"github.com/volchanskyi/opengate/server/internal/testutil"
)

func TestScopedSetsTheTenantAndItsAdminFlagForItsTransaction(t *testing.T) {
	db := testutil.NewTestStore(t).DB()
	for _, tc := range []struct {
		name    string
		isAdmin bool
		want    string
	}{
		{name: "technician", isAdmin: false, want: "false"},
		{name: "administrator", isAdmin: true, want: "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tenant := uuid.New()
			ctx := dbtx.WithTenant(context.Background(), tenant, tc.isAdmin)
			var gotTenant, gotAdmin string
			require.NoError(t, dbtx.Scoped(ctx, db, func(tx *sql.Tx) error {
				return tx.QueryRowContext(ctx,
					`SELECT current_setting('app.current_tenant'), current_setting('app.is_admin')`).
					Scan(&gotTenant, &gotAdmin)
			}))
			assert.Equal(t, tenant.String(), gotTenant)
			assert.Equal(t, tc.want, gotAdmin)
		})
	}
}

func TestScopedRefusesAContextWithNoTenant(t *testing.T) {
	err := dbtx.Scoped(context.Background(), nil, func(*sql.Tx) error { return nil })
	assert.ErrorIs(t, err, dbtx.ErrTenantRequired)
}

func TestAConsoleRequestGetsAConnectionWhileMachineWorkHoldsEveryPlace(t *testing.T) {
	db := testutil.NewTestStoreWithPool(t, 25).DB()
	machine := dbtx.WithDefaultTenant(context.Background(), false)
	release := make(chan struct{})
	var started, held sync.WaitGroup
	for range 20 {
		started.Add(1)
		held.Add(1)
		go func() {
			defer held.Done()
			_ = dbtx.Scoped(machine, db, func(*sql.Tx) error {
				started.Done()
				<-release
				return nil
			})
		}()
	}
	started.Wait()
	t.Cleanup(func() {
		close(release)
		held.Wait()
	})

	waiting, stopWaiting := context.WithTimeout(machine, 300*time.Millisecond)
	defer stopWaiting()
	err := dbtx.Scoped(waiting, db, func(*sql.Tx) error { return nil })
	assert.ErrorIs(t, err, context.DeadlineExceeded, "a twenty-first machine transaction waits for a place")
	_, err = dbtx.Held(waiting, db, func() (int, error) { return 1, nil })
	assert.ErrorIs(t, err, context.DeadlineExceeded, "a machine read outside a transaction waits too")

	console, stopConsole := context.WithTimeout(dbtx.WithConsole(machine), time.Second)
	defer stopConsole()
	assert.NoError(t, dbtx.Scoped(console, db, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(console, `SELECT 1`)
		return err
	}), "a technician's request takes one of the connections kept for the console")
}
