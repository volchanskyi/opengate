package dbtx_test

import (
	"context"
	"database/sql"
	"testing"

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
