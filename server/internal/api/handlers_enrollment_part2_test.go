package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/volchanskyi/opengate/server/internal/dbtx"
	"github.com/volchanskyi/opengate/server/internal/testutil"
)

func TestCreateEnrollmentToken(t *testing.T) {
	t.Parallel()
	t.Run("admin success", func(t *testing.T) {
		srv, cfg := newTestServerWithCert(t)
		_, adminToken := seedTestUser(t, srv, cfg, "admin@test.com", true)

		label := "test-token"
		maxUses := 5
		expiresInHours := 48
		customer := defaultCustomerOf(t, srv)
		body := CreateEnrollmentTokenRequest{
			OrganizationId: customer,
			Label:          &label,
			MaxUses:        &maxUses,
			ExpiresInHours: &expiresInHours,
		}

		w := doRequest(srv, http.MethodPost, "/api/v1/enrollment-tokens", adminToken, body)
		assert.Equal(t, http.StatusCreated, w.Code)

		var tok EnrollmentToken
		require.NoError(t, json.NewDecoder(w.Body).Decode(&tok))
		assert.Equal(t, "test-token", tok.Label)
		assert.Equal(t, 5, tok.MaxUses)
		assert.Equal(t, 0, tok.UseCount)
		assert.Equal(t, customer, tok.OrganizationId)
		assert.Nil(t, tok.SiteId)
		assert.NotEmpty(t, tok.Token)
		assert.Len(t, tok.Token, 64) // 32 bytes hex
	})

	t.Run("non-admin forbidden", func(t *testing.T) {
		srv, cfg := newTestServerWithCert(t)
		_, userToken := seedTestUser(t, srv, cfg, "user@test.com", false)

		body := CreateEnrollmentTokenRequest{}
		w := doRequest(srv, http.MethodPost, "/api/v1/enrollment-tokens", userToken, body)
		assert.Equal(t, http.StatusForbidden, w.Code)
	})

	t.Run("unauthenticated", func(t *testing.T) {
		srv, _ := newTestServerWithCert(t)

		body := CreateEnrollmentTokenRequest{}
		w := doRequest(srv, http.MethodPost, "/api/v1/enrollment-tokens", "", body)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
}

func TestCreateEnrollmentTokenPlacesItsMachinesInATenantCustomer(t *testing.T) {
	t.Parallel()
	srv, cfg := newTestServerWithCert(t)
	_, adminToken := seedTestUser(t, srv, cfg, "admin@test.com", true)
	ctx := testTenantContext(t)
	acme := testutil.SeedOrganization(t, ctx, srv.store, "Acme")
	headOffice := testutil.SeedSiteIn(t, ctx, srv.store, acme)
	elsewhere := testutil.SeedSite(t, ctx, srv.store)
	otherTenant := uuid.New()
	testutil.EnsureTenant(t, ctx, srv.store, otherTenant, "Other "+otherTenant.String()[:8])
	theirs := testutil.DefaultCustomer(t, dbtx.WithTenant(ctx, otherTenant, false), srv.store)

	t.Run("a customer and one of its sites", func(t *testing.T) {
		tok := createEnrollmentTokenViaAPI(t, srv, adminToken,
			CreateEnrollmentTokenRequest{OrganizationId: acme, SiteId: &headOffice.ID})
		assert.Equal(t, acme, tok.OrganizationId)
		require.NotNil(t, tok.SiteId)
		assert.Equal(t, headOffice.ID, *tok.SiteId)
	})

	refused := map[string]CreateEnrollmentTokenRequest{
		"no customer":                  {},
		"another tenant's customer":    {OrganizationId: theirs},
		"a site of another customer":   {OrganizationId: acme, SiteId: &elsewhere.ID},
		"a customer that is not there": {OrganizationId: uuid.New()},
	}
	for name, body := range refused {
		t.Run(name+" is refused", func(t *testing.T) {
			w := doRequest(srv, http.MethodPost, "/api/v1/enrollment-tokens", adminToken, body)
			assert.Equal(t, http.StatusBadRequest, w.Code)
		})
	}
}

func TestListEnrollmentTokens(t *testing.T) {
	t.Parallel()
	t.Run("returns created tokens", func(t *testing.T) {
		srv, cfg := newTestServerWithCert(t)
		_, adminToken := seedTestUser(t, srv, cfg, "admin@test.com", true)

		// Create two tokens.
		for _, label := range []string{"token-1", "token-2"} {
			l := label
			body := CreateEnrollmentTokenRequest{OrganizationId: defaultCustomerOf(t, srv), Label: &l}
			w := doRequest(srv, http.MethodPost, "/api/v1/enrollment-tokens", adminToken, body)
			require.Equal(t, http.StatusCreated, w.Code)
		}

		w := doRequest(srv, http.MethodGet, "/api/v1/enrollment-tokens", adminToken, nil)
		assert.Equal(t, http.StatusOK, w.Code)

		var tokens []EnrollmentToken
		require.NoError(t, json.NewDecoder(w.Body).Decode(&tokens))
		assert.Len(t, tokens, 2)
	})

	t.Run("empty list", func(t *testing.T) {
		srv, cfg := newTestServerWithCert(t)
		_, adminToken := seedTestUser(t, srv, cfg, "admin@test.com", true)

		w := doRequest(srv, http.MethodGet, "/api/v1/enrollment-tokens", adminToken, nil)
		assert.Equal(t, http.StatusOK, w.Code)

		var tokens []EnrollmentToken
		require.NoError(t, json.NewDecoder(w.Body).Decode(&tokens))
		assert.Empty(t, tokens)
	})

	t.Run("non-admin forbidden", func(t *testing.T) {
		srv, cfg := newTestServerWithCert(t)
		_, userToken := seedTestUser(t, srv, cfg, "user@test.com", false)

		w := doRequest(srv, http.MethodGet, "/api/v1/enrollment-tokens", userToken, nil)
		assert.Equal(t, http.StatusForbidden, w.Code)
	})
}
