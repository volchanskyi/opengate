package updater_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/volchanskyi/opengate/server/internal/updater"
)

// fakeObserver records every Observe call for the Instrumented decorator test.
type fakeObserver struct {
	calls []observerCall
}

type observerCall struct {
	op       string
	duration time.Duration
	ok       bool
}

func (f *fakeObserver) Observe(op string, d time.Duration, ok bool) {
	f.calls = append(f.calls, observerCall{op: op, duration: d, ok: ok})
}

// memDeviceUpdates is an in-memory DeviceUpdateRepository for testing the
// Instrumented decorator without needing Postgres.
type memDeviceUpdates struct {
	createErr error
	setErr    error
	listErr   error
	items     []*updater.DeviceUpdate
}

func (m *memDeviceUpdates) Create(_ context.Context, du *updater.DeviceUpdate) error {
	if m.createErr != nil {
		return m.createErr
	}
	m.items = append(m.items, du)
	return nil
}

func (m *memDeviceUpdates) SetStatus(_ context.Context, _ uuid.UUID, _ string, _ updater.Status, _ string) error {
	return m.setErr
}

func (m *memDeviceUpdates) ListByVersion(_ context.Context, _ string) ([]*updater.DeviceUpdate, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	return m.items, nil
}

// memEnrollments is an in-memory EnrollmentTokenRepository for the decorator test.
type memEnrollments struct {
	createErr error
	getErr    error
	listErr   error
	deleteErr error
	useErr    error
	items     []*updater.EnrollmentToken
}

func (m *memEnrollments) Create(_ context.Context, t *updater.EnrollmentToken) error {
	if m.createErr != nil {
		return m.createErr
	}
	m.items = append(m.items, t)
	return nil
}

func (m *memEnrollments) GetByToken(_ context.Context, _ string) (*updater.EnrollmentToken, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	if len(m.items) == 0 {
		return nil, sql.ErrNoRows
	}
	return m.items[0], nil
}

func (m *memEnrollments) List(_ context.Context, _ uuid.UUID) ([]*updater.EnrollmentToken, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	return m.items, nil
}

func (m *memEnrollments) Delete(_ context.Context, _ uuid.UUID) error { return m.deleteErr }

func (m *memEnrollments) RecordUse(_ context.Context, _, _ uuid.UUID) error { return m.useErr }

func (m *memEnrollments) ReserveUse(_ context.Context, _ uuid.UUID) (uuid.UUID, error) {
	return uuid.New(), m.useErr
}

func (m *memEnrollments) NameUse(_ context.Context, _, _ uuid.UUID) error { return m.useErr }

func (m *memEnrollments) ReleaseUse(_ context.Context, _ uuid.UUID) error { return m.useErr }

func TestInstrumentedDeviceUpdates_ObservesAllMethods(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("success paths", func(t *testing.T) {
		obs := &fakeObserver{}
		repo := updater.NewInstrumentedDeviceUpdates(&memDeviceUpdates{}, obs)

		require.NoError(t, repo.Create(ctx, &updater.DeviceUpdate{DeviceID: uuid.New(), Version: "1"}))
		require.NoError(t, repo.SetStatus(ctx, uuid.New(), "1", updater.StatusSuccess, ""))
		_, err := repo.ListByVersion(ctx, "1")
		require.NoError(t, err)

		require.Len(t, obs.calls, 3)
		assert.Equal(t, "updater.DeviceUpdate.Create", obs.calls[0].op)
		assert.True(t, obs.calls[0].ok)
		assert.Equal(t, "updater.DeviceUpdate.SetStatus", obs.calls[1].op)
		assert.True(t, obs.calls[1].ok)
		assert.Equal(t, "updater.DeviceUpdate.ListByVersion", obs.calls[2].op)
		assert.True(t, obs.calls[2].ok)
	})

	t.Run("error paths flip ok to false", func(t *testing.T) {
		obs := &fakeObserver{}
		failRepo := updater.NewInstrumentedDeviceUpdates(&memDeviceUpdates{
			createErr: sql.ErrConnDone,
			setErr:    sql.ErrConnDone,
			listErr:   sql.ErrConnDone,
		}, obs)

		require.Error(t, failRepo.Create(ctx, &updater.DeviceUpdate{}))
		require.Error(t, failRepo.SetStatus(ctx, uuid.New(), "1", updater.StatusFailed, "boom"))
		_, err := failRepo.ListByVersion(ctx, "1")
		require.Error(t, err)

		require.Len(t, obs.calls, 3)
		for _, c := range obs.calls {
			assert.False(t, c.ok)
		}
	})
}

func TestInstrumentedEnrollment_ObservesAllMethods(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("success paths", func(t *testing.T) {
		obs := &fakeObserver{}
		// Seed one item so GetByToken/List succeed.
		seeded := &memEnrollments{items: []*updater.EnrollmentToken{{ID: uuid.New(), Token: "tok"}}}
		repo := updater.NewInstrumentedEnrollment(seeded, obs)

		require.NoError(t, repo.Create(ctx, &updater.EnrollmentToken{ID: uuid.New()}))
		_, err := repo.GetByToken(ctx, "tok")
		require.NoError(t, err)
		_, err = repo.List(ctx, uuid.New())
		require.NoError(t, err)
		require.NoError(t, repo.Delete(ctx, uuid.New()))
		require.NoError(t, repo.RecordUse(ctx, uuid.New(), uuid.New()))
		_, err = repo.ReserveUse(ctx, uuid.New())
		require.NoError(t, err)
		require.NoError(t, repo.NameUse(ctx, uuid.New(), uuid.New()))
		require.NoError(t, repo.ReleaseUse(ctx, uuid.New()))

		require.Len(t, obs.calls, 8)
		wantOps := []string{
			"updater.Enrollment.Create",
			"updater.Enrollment.GetByToken",
			"updater.Enrollment.List",
			"updater.Enrollment.Delete",
			"updater.Enrollment.RecordUse",
			"updater.Enrollment.ReserveUse",
			"updater.Enrollment.NameUse",
			"updater.Enrollment.ReleaseUse",
		}
		for i, op := range wantOps {
			assert.Equal(t, op, obs.calls[i].op)
			assert.True(t, obs.calls[i].ok)
		}
	})

	t.Run("error paths flip ok to false", func(t *testing.T) {
		obs := &fakeObserver{}
		failRepo := updater.NewInstrumentedEnrollment(&memEnrollments{
			createErr: sql.ErrConnDone,
			getErr:    sql.ErrConnDone,
			listErr:   sql.ErrConnDone,
			deleteErr: sql.ErrConnDone,
			useErr:    sql.ErrConnDone,
		}, obs)

		require.Error(t, failRepo.Create(ctx, &updater.EnrollmentToken{}))
		_, err := failRepo.GetByToken(ctx, "x")
		require.Error(t, err)
		_, err = failRepo.List(ctx, uuid.New())
		require.Error(t, err)
		require.Error(t, failRepo.Delete(ctx, uuid.New()))
		require.Error(t, failRepo.RecordUse(ctx, uuid.New(), uuid.New()))
		_, err = failRepo.ReserveUse(ctx, uuid.New())
		require.Error(t, err)
		require.Error(t, failRepo.NameUse(ctx, uuid.New(), uuid.New()))
		require.Error(t, failRepo.ReleaseUse(ctx, uuid.New()))

		require.Len(t, obs.calls, 8)
		for _, c := range obs.calls {
			assert.False(t, c.ok)
		}
	})
}
