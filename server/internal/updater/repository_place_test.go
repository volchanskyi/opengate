package updater_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/volchanskyi/opengate/server/internal/dbtx"
	"github.com/volchanskyi/opengate/server/internal/testutil"
	"github.com/volchanskyi/opengate/server/internal/updater"
)

func TestPostgresEnrollment_Placement(t *testing.T) {
	t.Parallel()
	store := testutil.NewTestStore(t)
	repo := testutil.NewTestEnrollment(t, store)
	ctx := dbtx.WithDefaultTenant(context.Background(), true)
	creator := testutil.SeedUser(t, ctx, store)
	mint := func(t *testing.T, customer, site uuid.UUID) *updater.EnrollmentToken {
		return mintToken(t, ctx, repo, creator.ID, customer, site, 0)
	}

	t.Run("a token names its customer and one of its sites", func(t *testing.T) {
		acme := testutil.SeedOrganization(t, ctx, store, "Acme")
		headOffice := testutil.SeedSiteIn(t, ctx, store, acme)
		tok := mint(t, acme, headOffice.ID)

		got, err := repo.GetByToken(ctx, tok.Token)
		require.NoError(t, err)
		assert.Equal(t, acme, got.OrganizationID)
		assert.Equal(t, headOffice.ID, got.SiteID)
		listed := listedToken(t, ctx, repo, creator.ID, tok.ID)
		assert.Equal(t, acme, listed.OrganizationID)
		assert.Equal(t, headOffice.ID, listed.SiteID)
	})

	t.Run("deleting its site leaves the token its customer with no site", func(t *testing.T) {
		acme := testutil.SeedOrganization(t, ctx, store, "Acme")
		headOffice := testutil.SeedSiteIn(t, ctx, store, acme)
		tok := mint(t, acme, headOffice.ID)

		require.NoError(t, testutil.NewTestSites(t, store).Delete(ctx, headOffice.ID))

		got, err := repo.GetByToken(ctx, tok.Token)
		require.NoError(t, err, "a token outlives its site")
		assert.Equal(t, acme, got.OrganizationID)
		assert.Equal(t, uuid.Nil, got.SiteID)
	})

	t.Run("deleting its customer deletes the token", func(t *testing.T) {
		acme := testutil.SeedOrganization(t, ctx, store, "Acme")
		tok := mint(t, acme, uuid.Nil)

		require.NoError(t, testutil.NewTestOrganizations(t, store).Delete(ctx, acme))

		_, err := repo.GetByToken(ctx, tok.Token)
		assert.ErrorIs(t, err, updater.ErrNotFound)
	})

	t.Run("a token naming a site outside its customer is refused", func(t *testing.T) {
		acme := testutil.SeedOrganization(t, ctx, store, "Acme")
		elsewhere := testutil.SeedSite(t, ctx, store)
		err := repo.Create(ctx, placedToken(creator.ID, acme, elsewhere.ID))
		assert.ErrorIs(t, err, updater.ErrPlacementNotFound)
		assert.ErrorIs(t, repo.Create(ctx, placedToken(creator.ID, uuid.New(), uuid.Nil)),
			updater.ErrPlacementNotFound, "a customer that does not exist is refused")
	})

}
