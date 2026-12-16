package device_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/volchanskyi/opengate/server/internal/dbtx"
	"github.com/volchanskyi/opengate/server/internal/device"
	"github.com/volchanskyi/opengate/server/internal/testutil"
)

// signInAs signs a machine of hostname and operating system in and returns its number.
func signInAs(t *testing.T, ctx context.Context, devices device.Repository, hostname, os string) device.DeviceID {
	t.Helper()
	d := &device.Device{ID: uuid.New(), Hostname: hostname, OS: os, Status: device.StatusOffline}
	testutil.SignIn(t, ctx, devices, d)
	return d.ID
}

// readAll follows filter's pages from the first to the last.
func readAll(t *testing.T, ctx context.Context, devices device.Repository, filter device.Filter) []device.Page {
	t.Helper()
	var pages []device.Page
	for {
		page, err := devices.List(ctx, filter)
		require.NoError(t, err)
		pages = append(pages, page)
		require.Less(t, len(pages), 20, "the pages never reached their end")
		if page.Next.IsZero() {
			return pages
		}
		filter.After = page.Next
	}
}

func TestThePageAfterAMarkerStartsAfterItAcrossMachinesOfOneHostname(t *testing.T) {
	t.Parallel()
	devices, _, _, _ := newRepos(t)
	ctx := dbtx.WithDefaultTenant(context.Background(), false)

	want := map[device.DeviceID]bool{}
	for _, hostname := range []string{"zulu", "kiosk", "alpha", "kiosk", "kiosk", "alpha", "kiosk", "kiosk"} {
		want[signInAs(t, ctx, devices, hostname, "linux")] = true
	}

	pages := readAll(t, ctx, devices, device.Filter{Limit: 3})
	require.Len(t, pages, 3)
	assert.True(t, pages[0].Counted, "a first page carries its counts")
	assert.Equal(t, 8, pages[0].Total)
	assert.Equal(t, 8, pages[0].ScopeTotal)
	assert.False(t, pages[1].Counted, "a later page reads no counts")

	var order []*device.Device
	for _, p := range pages {
		assert.LessOrEqual(t, len(p.Devices), 3)
		for _, d := range p.Devices {
			assert.Truef(t, want[d.ID], "machine %s shows once and only once", d.ID)
			delete(want, d.ID)
			order = append(order, d)
		}
	}
	assert.Empty(t, want, "every machine shows on some page")
	for i := 1; i < len(order); i++ {
		a, b := order[i-1], order[i]
		inOrder := a.Hostname < b.Hostname || (a.Hostname == b.Hostname && a.ID.String() < b.ID.String())
		assert.Truef(t, inOrder, "%s %s runs ahead of %s %s", a.Hostname, a.ID, b.Hostname, b.ID)
	}
}

func TestEachFilterNarrowsThePageAndItsCountWithinTheScope(t *testing.T) {
	t.Parallel()
	devices, _, _, store := newRepos(t)
	ctx := dbtx.WithDefaultTenant(context.Background(), false)
	contoso := newCustomer(t, ctx, store, "Contoso")
	elsewhere := newCustomer(t, ctx, store, "Fabrikam")

	reception := signInAs(t, ctx, devices, "Reception-PC", "windows")
	server := signInAs(t, ctx, devices, "file-server", "linux")
	kiosk := signInAs(t, ctx, devices, "kiosk", "Linux")
	outside := signInAs(t, ctx, devices, "reception-annex", "windows")
	for _, id := range []device.DeviceID{reception, server, kiosk} {
		require.NoError(t, devices.UpdateOrganization(ctx, id, contoso))
	}
	require.NoError(t, devices.UpdateOrganization(ctx, outside, elsewhere))
	require.NoError(t, devices.SetStatus(ctx, server, device.StatusOnline))
	require.NoError(t, devices.SetStatus(ctx, kiosk, device.StatusConnecting))
	require.NoError(t, devices.SetMaintenance(ctx, kiosk, true, uuid.New(), "new screen"))

	cases := []struct {
		name   string
		filter device.Filter
		want   []device.DeviceID
	}{
		{"a search matches the hostname ignoring case", device.Filter{Search: "RECEPTION"}, []device.DeviceID{reception}},
		{"a search matches the operating system", device.Filter{Search: "linux"}, []device.DeviceID{server, kiosk}},
		{"online keeps online machines", device.Filter{Presence: device.PresenceOnline}, []device.DeviceID{server}},
		{"offline keeps every machine not online", device.Filter{Presence: device.PresenceOffline}, []device.DeviceID{kiosk, reception}},
		{"maintenance keeps machines in maintenance", device.Filter{InMaintenance: true}, []device.DeviceID{kiosk}},
		{"a set keeps the machines it names", device.Filter{Among: &device.IDSet{IDs: []device.DeviceID{server, outside}}}, []device.DeviceID{server}},
		{"an empty set keeps none", device.Filter{Among: &device.IDSet{}}, nil},
		{"an excluding set keeps the rest", device.Filter{Among: &device.IDSet{IDs: []device.DeviceID{server}, Exclude: true}}, []device.DeviceID{kiosk, reception}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			filter := tc.filter
			filter.OrganizationID = contoso
			page, err := devices.List(ctx, filter)
			require.NoError(t, err)
			var got []device.DeviceID
			for _, d := range page.Devices {
				got = append(got, d.ID)
			}
			assert.ElementsMatch(t, tc.want, got)
			assert.Equal(t, len(tc.want), page.Total, "the count names the machines the filter keeps")
			assert.Equal(t, 3, page.ScopeTotal, "the scope count names the customer's whole fleet")
		})
	}
}

func TestAMarkerThatNamesNoPositionStartsNothing(t *testing.T) {
	t.Parallel()
	devices, _, _, _ := newRepos(t)
	ctx := dbtx.WithDefaultTenant(context.Background(), false)
	signInAs(t, ctx, devices, "alpha", "linux")

	page, err := devices.List(ctx, device.Filter{After: device.Cursor{Hostname: "zzz", ID: uuid.New()}})
	require.NoError(t, err)
	assert.Empty(t, page.Devices, "a marker past the last machine reads an empty page")
	assert.True(t, page.Next.IsZero())
}
