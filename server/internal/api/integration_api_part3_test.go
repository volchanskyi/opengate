package api_test

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/volchanskyi/opengate/server/internal/db"
	"github.com/volchanskyi/opengate/server/internal/device"
	"github.com/volchanskyi/opengate/server/internal/testutil"
	"net/http"
	"testing"
)

func TestDeviceLifecycle(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	token := env.register(t, "devops@example.com", "pass1234")

	// Get current user to know the owner ID
	resp := env.doJSON(t, http.MethodGet, pathUsersMe, token, nil)
	var user db.User
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&user))
	resp.Body.Close()

	// Create a site via API
	resp = env.doJSON(t, http.MethodPost, pathSites, token, map[string]string{"name": "prod-servers"})
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var site device.Site
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&site))
	resp.Body.Close()
	assert.Equal(t, "prod-servers", site.Name)

	// Seed a device directly into the store (agents register via agentapi, not REST)
	d := &device.Device{
		ID:       uuid.New(),
		SiteID:   site.ID,
		Hostname: webServer01,
		OS:       "linux",
		Status:   db.StatusOnline,
	}
	testutil.SignIn(t, defaultTenantContext(), env.devices, d)

	t.Run("list devices in site", func(t *testing.T) {
		resp := env.doJSON(t, http.MethodGet, "/api/v1/devices?site_id="+site.ID.String(), token, nil)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var page struct{ Items []*device.Device }
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&page))
		require.Len(t, page.Items, 1)
		assert.Equal(t, webServer01, page.Items[0].Hostname)
	})

	t.Run("get single device", func(t *testing.T) {
		resp := env.doJSON(t, http.MethodGet, "/api/v1/devices/"+d.ID.String(), token, nil)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var d device.Device
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&d))
		assert.Equal(t, webServer01, d.Hostname)
		assert.Equal(t, "linux", d.OS)
	})

	t.Run("delete site ungroups devices", func(t *testing.T) {
		// Delete the site
		resp := env.doJSON(t, http.MethodDelete, "/api/v1/sites/"+site.ID.String(), token, nil)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusNoContent, resp.StatusCode)

		// Device should still exist but with null site_id
		resp2 := env.doJSON(t, http.MethodGet, "/api/v1/devices/"+d.ID.String(), token, nil)
		defer resp2.Body.Close()
		assert.Equal(t, http.StatusOK, resp2.StatusCode)
	})
}
