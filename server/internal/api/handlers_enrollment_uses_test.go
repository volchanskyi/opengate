package api

import (
	"encoding/json"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnrollCountsEachUse(t *testing.T) {
	t.Parallel()
	t.Run("twenty enrolments at once on a token of ten let in exactly ten", enrollLimitHoldsUnderARush)
	t.Run("an issuing failure leaves the use count where it was", enrollFailureLeavesTheCount)
	t.Run("a token with no limit counts every enrolment", enrollUnlimitedCountsEachUse)
}

func enrollLimitHoldsUnderARush(t *testing.T) {
	srv, cfg := newTestServerWithSigning(t)
	_, adminToken := seedTestUser(t, srv, cfg, "admin@test.com", true)
	limit := 10
	tok := createEnrollmentTokenViaAPI(t, srv, adminToken, CreateEnrollmentTokenRequest{MaxUses: &limit})

	codes := make([]int, 2*limit)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() {
			codes[i] = doRequest(srv, http.MethodPost, "/api/v1/enroll/"+tok.Token, "",
				EnrollRequest{CsrPem: testCSRPEM}).Code
		})
	}
	wg.Wait()

	tally := map[int]int{}
	for _, code := range codes {
		tally[code]++
	}
	assert.Equal(t, map[int]int{http.StatusOK: limit, http.StatusGone: limit}, tally)
	assert.Equal(t, limit, listedUseCount(t, srv, adminToken, tok.Id))
}

func enrollFailureLeavesTheCount(t *testing.T) {
	srv, cfg := newTestServerWithCert(t)
	_, adminToken := seedTestUser(t, srv, cfg, "admin@test.com", true)
	limit := 1
	tok := createEnrollmentTokenViaAPI(t, srv, adminToken, CreateEnrollmentTokenRequest{MaxUses: &limit})

	w := doRequest(srv, http.MethodPost, "/api/v1/enroll/"+tok.Token, "", EnrollRequest{CsrPem: testCSRPEM})
	require.Equal(t, http.StatusBadRequest, w.Code)

	assert.Zero(t, listedUseCount(t, srv, adminToken, tok.Id))
	w = doRequest(srv, http.MethodPost, "/api/v1/enroll/"+tok.Token, "", EnrollRequest{})
	assert.Equal(t, http.StatusOK, w.Code, "a token whose only enrolment failed still enrols")
}

func enrollUnlimitedCountsEachUse(t *testing.T) {
	srv, cfg := newTestServerWithSigning(t)
	_, adminToken := seedTestUser(t, srv, cfg, "admin@test.com", true)
	tok := createEnrollmentTokenViaAPI(t, srv, adminToken, CreateEnrollmentTokenRequest{})

	for range 3 {
		w := doRequest(srv, http.MethodPost, "/api/v1/enroll/"+tok.Token, "", EnrollRequest{CsrPem: testCSRPEM})
		require.Equal(t, http.StatusOK, w.Code)
	}
	assert.Equal(t, 3, listedUseCount(t, srv, adminToken, tok.Id))
}

// listedUseCount reads one token's use count from the administrator's token list.
func listedUseCount(t *testing.T, srv *Server, adminToken string, id uuid.UUID) int {
	t.Helper()
	w := doRequest(srv, http.MethodGet, "/api/v1/enrollment-tokens", adminToken, nil)
	require.Equal(t, http.StatusOK, w.Code)
	var tokens []EnrollmentToken
	require.NoError(t, json.NewDecoder(w.Body).Decode(&tokens))
	for _, tok := range tokens {
		if tok.Id == id {
			return tok.UseCount
		}
	}
	require.Failf(t, "token missing", "token %s is not in the list", id)
	return 0
}
