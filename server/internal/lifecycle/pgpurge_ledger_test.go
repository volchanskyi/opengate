package lifecycle

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/volchanskyi/opengate/server/internal/db"
	"github.com/volchanskyi/opengate/server/internal/dbtx"
	"github.com/volchanskyi/opengate/server/internal/testutil"
	"github.com/volchanskyi/opengate/server/internal/updater"
)

// seedCertifiedDevice files a device in a tenant with two ledger rows naming it.
func seedCertifiedDevice(t *testing.T, store *db.PostgresStore, tenantID uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := dbtx.WithTenant(context.Background(), tenantID, false)
	testutil.EnsureTenant(t, ctx, store, tenantID, "Tenant "+tenantID.String()[:8])
	site := testutil.SeedSite(t, ctx, store)
	device := testutil.SeedDevice(t, ctx, store, site.ID)
	for i := 0; i < 2; i++ {
		_, err := store.DB().Exec(
			`INSERT INTO device_certificates
			   (fingerprint, device_id, issuer_hash, serial, not_before, not_after, source, issued_at)
			 VALUES (decode(md5($1::text || $2::text) || md5($2::text || $1::text), 'hex'), $1::uuid,
			         decode(repeat('ab', 48), 'hex'),
			         $2::text, NOW(), NOW() + INTERVAL '90 days', 'enroll', NOW())`,
			device.ID, fmt.Sprint(i))
		require.NoError(t, err)
	}
	return device.ID
}

func ledgerRows(t *testing.T, store *db.PostgresStore, deviceID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, store.DB().QueryRow(
		`SELECT count(*) FROM device_certificates WHERE device_id = $1`, deviceID).Scan(&n))
	return n
}

func TestPurgeRemovesLedgerRows(t *testing.T) {
	store := testutil.NewTestStore(t)
	purger := NewPostgresPurger(store.DB(), nil)
	tenant, other := uuid.New(), uuid.New()
	deleted := seedCertifiedDevice(t, store, tenant)
	kept := seedCertifiedDevice(t, store, other)

	require.NoError(t, purger.DeleteDevice(context.Background(), tenant, deleted))
	assert.Zero(t, ledgerRows(t, store, deleted))
	assert.Equal(t, 2, ledgerRows(t, store, kept))

	sibling := seedCertifiedDevice(t, store, tenant)
	_, err := purger.DeleteTenantDevices(context.Background(), tenant)
	require.NoError(t, err)
	assert.Zero(t, ledgerRows(t, store, sibling))
	assert.Equal(t, 2, ledgerRows(t, store, kept), "another tenant's machines keep their certificates")
}

// enrolledAs reads the machine each use of a token names, a cleared use reading uuid.Nil.
func enrolledAs(t *testing.T, store *db.PostgresStore, tenantID, tokenID uuid.UUID) []uuid.UUID {
	t.Helper()
	var machines []uuid.UUID
	ctx := dbtx.WithTenant(context.Background(), tenantID, false)
	require.NoError(t, dbtx.Scoped(ctx, store.DB(), func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx,
			`SELECT COALESCE(device_id, '00000000-0000-0000-0000-000000000000'::uuid)
			   FROM enrollment_uses WHERE token_id = $1`, tokenID)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var machine uuid.UUID
			if err := rows.Scan(&machine); err != nil {
				return err
			}
			machines = append(machines, machine)
		}
		return rows.Err()
	}))
	return machines
}

// enrolWith records one use of a fresh token in the tenant naming machine, and returns the token.
func enrolWith(t *testing.T, store *db.PostgresStore, tenantID, machine uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := dbtx.WithTenant(context.Background(), tenantID, false)
	tokens := testutil.NewTestEnrollment(t, store)
	token := &updater.EnrollmentToken{
		ID: uuid.New(), Token: uuid.New().String(), CreatedBy: testutil.SeedUser(t, ctx, store).ID,
		OrganizationID: testutil.DefaultCustomer(t, ctx, store), ExpiresAt: time.Now().Add(time.Hour),
	}
	require.NoError(t, tokens.Create(ctx, token))
	require.NoError(t, tokens.RecordUse(ctx, token.ID, machine))
	return token.ID
}

func TestPurgeClearsTheMachineFromItsEnrolmentAndKeepsTheUse(t *testing.T) {
	store := testutil.NewTestStore(t)
	purger := NewPostgresPurger(store.DB(), nil)
	tenant, other := uuid.New(), uuid.New()
	deleted := seedCertifiedDevice(t, store, tenant)
	kept := seedCertifiedDevice(t, store, other)
	deletedToken := enrolWith(t, store, tenant, deleted)
	keptToken := enrolWith(t, store, other, kept)

	require.NoError(t, purger.DeleteDevice(context.Background(), tenant, deleted))
	assert.Equal(t, []uuid.UUID{uuid.Nil}, enrolledAs(t, store, tenant, deletedToken),
		"the use still counts against its token, and names no machine")
	assert.Equal(t, []uuid.UUID{kept}, enrolledAs(t, store, other, keptToken))

	sibling := seedCertifiedDevice(t, store, tenant)
	siblingToken := enrolWith(t, store, tenant, sibling)
	_, err := purger.DeleteTenantDevices(context.Background(), tenant)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{uuid.Nil}, enrolledAs(t, store, tenant, siblingToken))
	assert.Equal(t, []uuid.UUID{kept}, enrolledAs(t, store, other, keptToken),
		"another tenant's enrolments keep their machines")
}
