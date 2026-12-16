package device_test

import (
	"context"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/volchanskyi/opengate/server/internal/dbtx"
	"github.com/volchanskyi/opengate/server/internal/device"
	"github.com/volchanskyi/opengate/server/internal/testutil"
	"testing"
)

func TestPostgresDevices_CRUD(t *testing.T) {
	t.Parallel()
	devices, sites, _, _ := newRepos(t)
	ctx := dbtx.WithDefaultTenant(context.Background(), true)

	g := &device.Site{ID: uuid.New(), Name: "g-" + uuid.New().String()[:8]}
	require.NoError(t, sites.Create(ctx, g))

	t.Run("upsert and get", func(t *testing.T) {
		d := &device.Device{
			ID:       uuid.New(),
			SiteID:   g.ID,
			Hostname: "h-" + uuid.New().String()[:8],
			OS:       "linux",
			Status:   device.StatusOffline,
		}
		testutil.SignIn(t, ctx, devices, d)

		got, err := devices.Get(ctx, d.ID)
		require.NoError(t, err)
		assert.Equal(t, d.Hostname, got.Hostname)
		assert.Equal(t, device.StatusOffline, got.Status)
		assert.Equal(t, []string{}, got.Capabilities)
	})

	t.Run("get not found", func(t *testing.T) {
		_, err := devices.Get(ctx, uuid.New())
		assert.ErrorIs(t, err, device.ErrDeviceNotFound)
	})

	t.Run("list by site", func(t *testing.T) {
		dsPage, err := devices.List(ctx, device.Filter{SiteID: g.ID})
		ds := dsPage.Devices
		require.NoError(t, err)
		assert.GreaterOrEqual(t, len(ds), 1)
	})

	t.Run("list all", func(t *testing.T) {
		dsPage, err := devices.List(ctx, device.Filter{})
		ds := dsPage.Devices
		require.NoError(t, err)
		assert.GreaterOrEqual(t, len(ds), 1)
	})

	t.Run("counts roll up the tenant fleet", func(t *testing.T) {
		counts, err := devices.Counts(ctx, uuid.Nil)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, counts.Total, 1)
		assert.LessOrEqual(t, counts.Online, counts.Total)
		assert.LessOrEqual(t, counts.Maintenance, counts.Total)
	})

	t.Run("update site", func(t *testing.T) {
		d := &device.Device{ID: uuid.New(), SiteID: g.ID, Hostname: "moveme", OS: "linux", Status: device.StatusOffline}
		testutil.SignIn(t, ctx, devices, d)

		g2 := &device.Site{ID: uuid.New(), Name: "g2-" + uuid.New().String()[:8]}
		require.NoError(t, sites.Create(ctx, g2))

		require.NoError(t, devices.UpdateSite(ctx, d.ID, g2.ID))
		got, err := devices.Get(ctx, d.ID)
		require.NoError(t, err)
		assert.Equal(t, g2.ID, got.SiteID)
	})

	t.Run("set status flips to online", func(t *testing.T) {
		d := &device.Device{ID: uuid.New(), SiteID: g.ID, Hostname: "stat", OS: "linux", Status: device.StatusOffline}
		testutil.SignIn(t, ctx, devices, d)

		require.NoError(t, devices.SetStatus(ctx, d.ID, device.StatusOnline))
		got, err := devices.Get(ctx, d.ID)
		require.NoError(t, err)
		assert.Equal(t, device.StatusOnline, got.Status)
	})

	t.Run("reset all statuses turns online to offline", func(t *testing.T) {
		d := &device.Device{ID: uuid.New(), SiteID: g.ID, Hostname: "reset", OS: "linux", Status: device.StatusOnline}
		testutil.SignIn(t, ctx, devices, d)
		require.NoError(t, devices.ResetAllStatuses(ctx))

		got, err := devices.Get(ctx, d.ID)
		require.NoError(t, err)
		assert.Equal(t, device.StatusOffline, got.Status)
	})

	t.Run("delete", func(t *testing.T) {
		d := &device.Device{ID: uuid.New(), SiteID: g.ID, Hostname: "del", OS: "linux", Status: device.StatusOffline}
		testutil.SignIn(t, ctx, devices, d)
		require.NoError(t, devices.Delete(ctx, d.ID))

		_, err := devices.Get(ctx, d.ID)
		assert.ErrorIs(t, err, device.ErrDeviceNotFound)
	})

	t.Run("delete missing", func(t *testing.T) {
		err := devices.Delete(ctx, uuid.New())
		assert.ErrorIs(t, err, device.ErrDeviceNotFound)
	})
}
