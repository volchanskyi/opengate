package device_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/volchanskyi/opengate/server/internal/db"
	"github.com/volchanskyi/opengate/server/internal/dbtx"
	"github.com/volchanskyi/opengate/server/internal/device"
	"github.com/volchanskyi/opengate/server/internal/testutil"
	"github.com/volchanskyi/opengate/server/internal/updater"
)

// enrolWith records machine as enrolled with a token of ctx's tenant placing it in customer and
// site, as the enrol endpoint does before the machine first connects.
func enrolWith(t *testing.T, ctx context.Context, store *db.PostgresStore, customer, site, machine uuid.UUID) {
	t.Helper()
	tokens := testutil.NewTestEnrollment(t, store)
	tok := &updater.EnrollmentToken{ID: uuid.New(), Token: uuid.New().String(),
		CreatedBy: testutil.SeedUser(t, ctx, store).ID, OrganizationID: customer, SiteID: site,
		ExpiresAt: time.Now().Add(time.Hour)}
	require.NoError(t, tokens.Create(ctx, tok))
	require.NoError(t, tokens.RecordUse(ctx, tok.ID, machine))
}

func TestAFirstSignInLandsInItsTokensCustomerAndSite(t *testing.T) {
	t.Parallel()
	devices, _, _, store := newRepos(t)
	ctx := dbtx.WithDefaultTenant(context.Background(), false)
	acme := newCustomer(t, ctx, store, "Acme")
	headOffice := newSite(t, ctx, store, acme, "Head Office")
	d := &device.Device{ID: uuid.New(), Hostname: "acme-ws01", Status: device.StatusOnline}
	enrolWith(t, ctx, store, acme, headOffice.ID, d.ID)

	signedIn := testutil.SignIn(t, ctx, devices, d)

	assert.Equal(t, acme, signedIn.OrganizationID)
	assert.Equal(t, headOffice.ID, signedIn.SiteID)
	got, err := devices.Get(ctx, d.ID)
	require.NoError(t, err)
	assert.Equal(t, acme, got.OrganizationID)
	assert.Equal(t, headOffice.ID, got.SiteID)

	warehouse := newSite(t, ctx, store, acme, "Warehouse")
	require.NoError(t, devices.UpdateSite(ctx, d.ID, warehouse.ID))
	again := testutil.SignIn(t, ctx, devices, d)
	assert.Equal(t, warehouse.ID, again.SiteID, "a reconnect keeps the site a technician moved it to")
}

func TestAFirstSignInNeverReadsAnotherTenantsUseRow(t *testing.T) {
	t.Parallel()
	devices, _, _, store := newRepos(t)
	ctx := dbtx.WithDefaultTenant(context.Background(), false)
	other := uuid.New()
	otherCtx := dbtx.WithTenant(context.Background(), other, false)
	testutil.EnsureTenant(t, context.Background(), store, other, "Other "+other.String()[:8])
	theirs := testutil.DefaultCustomer(t, otherCtx, store)
	theirSite := newSite(t, otherCtx, store, theirs, "Their Office")
	d := &device.Device{ID: uuid.New(), Hostname: "stray-ws01", Status: device.StatusOnline}
	enrolWith(t, otherCtx, store, theirs, theirSite.ID, d.ID)

	signedIn := testutil.SignIn(t, ctx, devices, d)

	assert.Equal(t, dbtx.DefaultTenantID, signedIn.TenantID)
	assert.Equal(t, testutil.DefaultCustomer(t, ctx, store), signedIn.OrganizationID,
		"a use row in another tenant places nothing")
	assert.Equal(t, uuid.Nil, signedIn.SiteID)
}
