package updater_test

import (
	"context"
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

func TestPostgresDeviceUpdates_CRUD(t *testing.T) {
	t.Parallel()
	store := testutil.NewTestStore(t)
	repo := testutil.NewTestDeviceUpdates(t, store)
	ctx := dbtx.WithDefaultTenant(context.Background(), true)

	site := testutil.SeedSite(t, ctx, store)
	device := testutil.SeedDevice(t, ctx, store, site.ID)

	t.Run("create populates ID and persists", func(t *testing.T) {
		du := &updater.DeviceUpdate{
			DeviceID: device.ID,
			Version:  "1.2.3",
			Status:   updater.StatusPending,
		}
		require.NoError(t, repo.Create(ctx, du))
		assert.Greater(t, du.ID, int64(0))

		list, err := repo.ListByVersion(ctx, "1.2.3")
		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.Equal(t, updater.StatusPending, list[0].Status)
		assert.Nil(t, list[0].AckedAt)
	})

	t.Run("set status to success acks", func(t *testing.T) {
		require.NoError(t, repo.SetStatus(ctx, device.ID, "1.2.3", updater.StatusSuccess, ""))

		list, err := repo.ListByVersion(ctx, "1.2.3")
		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.Equal(t, updater.StatusSuccess, list[0].Status)
		require.NotNil(t, list[0].AckedAt)
	})

	t.Run("set status on missing record returns not found", func(t *testing.T) {
		err := repo.SetStatus(ctx, uuid.New(), "9.9.9", updater.StatusSuccess, "")
		require.Error(t, err)
	})
}

func TestPostgresDeviceUpdates_TenantDeny(t *testing.T) {
	t.Parallel()
	store := testutil.NewTestStore(t)
	repo := testutil.NewTestDeviceUpdates(t, store)
	tenantB := uuid.New()
	ctxA := dbtx.WithDefaultTenant(context.Background(), false)
	ctxB := dbtx.WithTenant(context.Background(), tenantB, false)
	testutil.EnsureTenant(t, context.Background(), store, tenantB, "Tenant "+tenantB.String()[:8])

	groupA := testutil.SeedSite(t, ctxA, store)
	groupB := testutil.SeedSite(t, ctxB, store)
	deviceA := testutil.SeedDevice(t, ctxA, store, groupA.ID)
	deviceB := testutil.SeedDevice(t, ctxB, store, groupB.ID)
	require.NoError(t, repo.Create(ctxA, &updater.DeviceUpdate{DeviceID: deviceA.ID, Version: "tenant-deny", Status: updater.StatusPending}))
	require.NoError(t, repo.Create(ctxB, &updater.DeviceUpdate{DeviceID: deviceB.ID, Version: "tenant-deny", Status: updater.StatusPending}))

	updates, err := repo.ListByVersion(ctxA, "tenant-deny")
	require.NoError(t, err)
	require.Len(t, updates, 1)
	assert.Equal(t, deviceA.ID, updates[0].DeviceID)
	err = repo.SetStatus(ctxA, deviceB.ID, "tenant-deny", updater.StatusSuccess, "")
	assert.ErrorIs(t, err, updater.ErrNotFound)

	_, err = repo.ListByVersion(context.Background(), "tenant-deny")
	assert.ErrorIs(t, err, dbtx.ErrTenantRequired)
}

// enrolledMachines reads the machines a token's use rows name, a use not yet named reading none.
func enrolledMachines(t *testing.T, store *db.PostgresStore, tokenID uuid.UUID) []uuid.UUID {
	t.Helper()
	rows, err := store.DB().Query(
		`SELECT device_id FROM enrollment_uses WHERE token_id = $1 AND device_id IS NOT NULL`, tokenID)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	machines := []uuid.UUID{}
	for rows.Next() {
		var machine uuid.UUID
		require.NoError(t, rows.Scan(&machine))
		machines = append(machines, machine)
	}
	require.NoError(t, rows.Err())
	return machines
}

// listedUseCount reads one token's use count as the administrator's token list shows it.
func listedUseCount(t *testing.T, ctx context.Context, repo updater.EnrollmentTokenRepository, creator, tokenID uuid.UUID) int {
	t.Helper()
	return listedToken(t, ctx, repo, creator, tokenID).UseCount
}

// listedToken reads one token as the administrator's token list shows it.
func listedToken(t *testing.T, ctx context.Context, repo updater.EnrollmentTokenRepository, creator, tokenID uuid.UUID) *updater.EnrollmentToken {
	t.Helper()
	tokens, err := repo.List(ctx, creator)
	require.NoError(t, err)
	for _, tok := range tokens {
		if tok.ID == tokenID {
			return tok
		}
	}
	require.Failf(t, "token missing", "token %s is not in its creator's list", tokenID)
	return nil
}

// mintToken creates a token of creator's that places its machines in customer and site and
// allows maxUses enrolments, none meaning no limit.
func mintToken(t *testing.T, ctx context.Context, repo updater.EnrollmentTokenRepository,
	creator, customer, site uuid.UUID, maxUses int,
) *updater.EnrollmentToken {
	t.Helper()
	tok := placedToken(creator, customer, site)
	tok.MaxUses = maxUses
	require.NoError(t, repo.Create(ctx, tok))
	return tok
}

// placedToken is an unlimited token of creator's that places its machines in customer and site.
func placedToken(creator, customer, site uuid.UUID) *updater.EnrollmentToken {
	return &updater.EnrollmentToken{ID: uuid.New(), Token: uuid.New().String(), CreatedBy: creator,
		OrganizationID: customer, SiteID: site, ExpiresAt: time.Now().Add(time.Hour)}
}

func TestPostgresEnrollment_CRUD(t *testing.T) {
	t.Parallel()
	store := testutil.NewTestStore(t)
	repo := testutil.NewTestEnrollment(t, store)
	ctx := dbtx.WithDefaultTenant(context.Background(), true)

	creator := testutil.SeedUser(t, ctx, store)
	customer := testutil.DefaultCustomer(t, ctx, store)
	mint := func(t *testing.T, customer, site uuid.UUID, maxUses int) *updater.EnrollmentToken {
		return mintToken(t, ctx, repo, creator.ID, customer, site, maxUses)
	}

	t.Run("create and get by token", func(t *testing.T) {
		tok := &updater.EnrollmentToken{
			ID:             uuid.New(),
			Token:          "test-token-abc",
			Label:          "test",
			CreatedBy:      creator.ID,
			OrganizationID: customer,
			MaxUses:        10,
			ExpiresAt:      time.Now().Add(24 * time.Hour),
		}
		require.NoError(t, repo.Create(ctx, tok))

		got, err := repo.GetByToken(ctx, "test-token-abc")
		require.NoError(t, err)
		assert.Equal(t, tok.ID, got.ID)
		assert.Equal(t, "test", got.Label)
		assert.Equal(t, 0, got.UseCount)
	})

	t.Run("get unknown token returns sql.ErrNoRows-like error", func(t *testing.T) {
		_, err := repo.GetByToken(ctx, "nonexistent-token")
		require.Error(t, err)
	})

	t.Run("list scopes to created_by", func(t *testing.T) {
		other := testutil.SeedUser(t, ctx, store)
		mint(t, customer, uuid.Nil, 1)
		mintToken(t, ctx, repo, other.ID, customer, uuid.Nil, 1)

		mine, err := repo.List(ctx, creator.ID)
		require.NoError(t, err)
		for _, tok := range mine {
			assert.Equal(t, creator.ID, tok.CreatedBy)
		}
	})

	t.Run("an enrolment leaves a row naming its token and its machine", func(t *testing.T) {
		tok := mint(t, customer, uuid.Nil, 0)
		first, second := uuid.New(), uuid.New()

		require.NoError(t, repo.RecordUse(ctx, tok.ID, first))
		require.NoError(t, repo.RecordUse(ctx, tok.ID, second))

		assert.ElementsMatch(t, []uuid.UUID{first, second}, enrolledMachines(t, store, tok.ID))
		assert.Equal(t, 2, listedUseCount(t, ctx, repo, creator.ID, tok.ID),
			"a token's use count is the number of its enrolments")
	})

	t.Run("recording a use of a missing token returns not found", func(t *testing.T) {
		assert.ErrorIs(t, repo.RecordUse(ctx, uuid.New(), uuid.New()), updater.ErrNotFound)
	})

	t.Run("a token with a limit reads its uses on the enrol read", func(t *testing.T) {
		tok := mint(t, customer, uuid.Nil, 5)
		require.NoError(t, repo.RecordUse(ctx, tok.ID, uuid.New()))
		require.NoError(t, repo.RecordUse(ctx, tok.ID, uuid.New()))

		got, err := repo.GetByToken(ctx, tok.Token)
		require.NoError(t, err)
		assert.Equal(t, 2, got.UseCount)
	})

	t.Run("a reservation holds a use until it is released", func(t *testing.T) {
		tok := mint(t, customer, uuid.Nil, 2)

		named, err := repo.ReserveUse(ctx, tok.ID)
		require.NoError(t, err)
		released, err := repo.ReserveUse(ctx, tok.ID)
		require.NoError(t, err)
		_, err = repo.ReserveUse(ctx, tok.ID)
		require.ErrorIs(t, err, updater.ErrExhausted, "a third use of a token of two is refused")

		machine := uuid.New()
		require.NoError(t, repo.NameUse(ctx, named, machine))
		require.NoError(t, repo.ReleaseUse(ctx, released))
		assert.Equal(t, []uuid.UUID{machine}, enrolledMachines(t, store, tok.ID))

		_, err = repo.ReserveUse(ctx, tok.ID)
		require.NoError(t, err, "a released use is free again")
	})

	t.Run("a reservation on a missing token or use returns not found", func(t *testing.T) {
		_, err := repo.ReserveUse(ctx, uuid.New())
		assert.ErrorIs(t, err, updater.ErrNotFound)
		assert.ErrorIs(t, repo.NameUse(ctx, uuid.New(), uuid.New()), updater.ErrNotFound)
		assert.ErrorIs(t, repo.ReleaseUse(ctx, uuid.New()), updater.ErrNotFound)
	})

	t.Run("delete then get returns error", func(t *testing.T) {
		tok := mint(t, customer, uuid.Nil, 1)

		require.NoError(t, repo.Delete(ctx, tok.ID))
		_, err := repo.GetByToken(ctx, tok.Token)
		require.Error(t, err)
	})
}

func TestPostgresEnrollment_TenantDeny(t *testing.T) {
	t.Parallel()
	store := testutil.NewTestStore(t)
	repo := testutil.NewTestEnrollment(t, store)
	tenantB := uuid.New()
	ctxA := dbtx.WithDefaultTenant(context.Background(), false)
	ctxB := dbtx.WithTenant(context.Background(), tenantB, false)
	testutil.EnsureTenant(t, context.Background(), store, tenantB, "Tenant "+tenantB.String()[:8])

	creatorA := testutil.SeedUser(t, ctxA, store)
	creatorB := testutil.SeedUser(t, ctxB, store)
	customerA := testutil.DefaultCustomer(t, ctxA, store)
	customerB := testutil.DefaultCustomer(t, ctxB, store)
	tokenA := &updater.EnrollmentToken{
		ID:             uuid.New(),
		Token:          "tenant-a-" + uuid.New().String(),
		CreatedBy:      creatorA.ID,
		OrganizationID: customerA,
		MaxUses:        1,
		ExpiresAt:      time.Now().Add(time.Hour),
	}
	tokenB := &updater.EnrollmentToken{
		ID:             uuid.New(),
		Token:          "tenant-b-" + uuid.New().String(),
		CreatedBy:      creatorB.ID,
		OrganizationID: customerB,
		MaxUses:        1,
		ExpiresAt:      time.Now().Add(time.Hour),
	}
	require.NoError(t, repo.Create(ctxA, tokenA))
	require.NoError(t, repo.Create(ctxB, tokenB))
	assert.ErrorIs(t, repo.Create(ctxA, placedToken(creatorA.ID, customerB, uuid.Nil)),
		updater.ErrPlacementNotFound, "a token never names another tenant's customer")

	_, err := repo.GetByToken(ctxA, tokenB.Token)
	assert.ErrorIs(t, err, updater.ErrNotFound)
	tokens, err := repo.List(ctxA, creatorB.ID)
	require.NoError(t, err)
	assert.Empty(t, tokens)
	err = repo.RecordUse(ctxA, tokenB.ID, uuid.New())
	assert.ErrorIs(t, err, updater.ErrNotFound)
	_, err = repo.ReserveUse(ctxA, tokenB.ID)
	assert.ErrorIs(t, err, updater.ErrNotFound)
	assert.Empty(t, enrolledMachines(t, store, tokenB.ID), "a refused use writes nothing")
	err = repo.Delete(ctxA, tokenB.ID)
	assert.ErrorIs(t, err, updater.ErrNotFound)

	_, err = repo.List(context.Background(), creatorA.ID)
	assert.ErrorIs(t, err, dbtx.ErrTenantRequired)
}
