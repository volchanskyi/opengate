package api

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/volchanskyi/opengate/server/internal/device"
	"github.com/volchanskyi/opengate/server/internal/telemetry"
	"github.com/volchanskyi/opengate/server/internal/testutil"
)

// listPage reads one page of the device list at path as the holder of token.
func listPage(t *testing.T, srv *Server, path, token string) DevicePage {
	t.Helper()
	w := doRequest(srv, http.MethodGet, path, token, nil)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var page DevicePage
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
	return page
}

// idsOn lists the machine numbers a page shows.
func idsOn(page DevicePage) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(page.Items))
	for _, d := range page.Items {
		ids = append(ids, d.Id)
	}
	return ids
}

func TestTheHealthFilterKeepsTheMachinesOfItsBand(t *testing.T) {
	t.Parallel()
	srv, cfg := newTestServer(t)
	_, token := seedTestUser(t, srv, cfg, "health@example.com", false)
	ctx := testTenantContext(t)

	machines := map[string]uuid.UUID{}
	for _, name := range []string{"healthy", "watch", "anomalous", "silent"} {
		d := &device.Device{ID: uuid.New(), Hostname: name, OS: "linux", Status: device.StatusOnline}
		testutil.SignIn(t, ctx, srv.devices, d)
		machines[name] = d.ID
	}
	var readings []telemetry.InstantValue
	for name, rate := range map[string]float64{"healthy": 0.05, "watch": 0.1, "anomalous": 0.3} {
		readings = append(readings, rateOf(machines[name], rate)...)
	}
	srv.telemetryReader = &fakeMetricsReader{instant: readings}

	for _, band := range []string{"healthy", "watch", "anomalous"} {
		page := listPage(t, srv, "/api/v1/devices?health="+band, token)
		assert.Equal(t, []uuid.UUID{machines[band]}, idsOn(page), "the %s band", band)
		require.NotNil(t, page.Total)
		require.NotNil(t, page.ScopeTotal)
		assert.Equal(t, 1, *page.Total)
		assert.Equal(t, 4, *page.ScopeTotal)
	}
	unknown := listPage(t, srv, "/api/v1/devices?health=unknown", token)
	assert.Equal(t, []uuid.UUID{machines["silent"]}, idsOn(unknown), "unknown is the machine with no reading")
}

func TestAFailedHealthReadingLeavesEveryMachineUnknown(t *testing.T) {
	t.Parallel()
	srv, cfg := newTestServer(t)
	_, token := seedTestUser(t, srv, cfg, "health-down@example.com", false)
	machine := seedOwnedDevice(t, srv)
	srv.telemetryReader = &fakeMetricsReader{instantErr: errors.New("store unreachable")}

	assert.Empty(t, listPage(t, srv, "/api/v1/devices?health=healthy", token).Items)
	assert.Equal(t, []uuid.UUID{machine.ID}, idsOn(listPage(t, srv, "/api/v1/devices?health=unknown", token)),
		"the dashboard counts every machine unknown, and the list it links to agrees")
}

func TestAPageEndsWhereItsCursorSaysAndHostnamesMayHoldABar(t *testing.T) {
	t.Parallel()
	srv, cfg := newTestServer(t)
	_, token := seedTestUser(t, srv, cfg, "pages@example.com", false)
	ctx := testTenantContext(t)
	want := map[uuid.UUID]bool{}
	for _, name := range []string{"lab|one", "lab|one", "lab|two"} {
		d := &device.Device{ID: uuid.New(), Hostname: name, OS: "linux", Status: device.StatusOffline}
		testutil.SignIn(t, ctx, srv.devices, d)
		want[d.ID] = true
	}

	page := listPage(t, srv, "/api/v1/devices?limit=1", token)
	seen := idsOn(page)
	for page.NextCursor != nil {
		page = listPage(t, srv, "/api/v1/devices?limit=1&cursor="+url.QueryEscape(*page.NextCursor), token)
		assert.Nil(t, page.Total, "a later page carries no counts")
		seen = append(seen, idsOn(page)...)
		require.LessOrEqual(t, len(seen), 3, "the pages never reached their end")
	}
	assert.Len(t, seen, 3)
	for _, id := range seen {
		assert.True(t, want[id], "machine %s shows once", id)
		delete(want, id)
	}
}

func TestACursorThatNamesNoPositionIsRefused(t *testing.T) {
	t.Parallel()
	srv, cfg := newTestServer(t)
	_, token := seedTestUser(t, srv, cfg, "cursor@example.com", false)
	encode := func(raw string) string { return base64.RawURLEncoding.EncodeToString([]byte(raw)) }

	for name, cursor := range map[string]string{
		"not base64":     "%%%",
		"no bar":         encode("host-only"),
		"no machine":     encode("host|not-a-number"),
		"the zero value": encode("host|" + uuid.Nil.String()),
	} {
		w := doRequest(srv, http.MethodGet, "/api/v1/devices?cursor="+url.QueryEscape(cursor), token, nil)
		assert.Equal(t, http.StatusBadRequest, w.Code, "%s: %s", name, w.Body.String())
	}
}
