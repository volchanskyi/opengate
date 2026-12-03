package main

import (
	"context"

	"net/http"
	"net/http/httptest"

	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// refusingServer answers every enrollment with one status and body.
func refusingServer(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server
}

// enrollAgainst asks one machine to enroll and returns whatever came back.
func enrollAgainst(t *testing.T, server *httptest.Server) error {
	t.Helper()
	_, err := EnrollAgent(context.Background(), EnrollOptions{
		BaseURL:         server.URL,
		EnrollmentToken: "enroll-token",
	})
	return err
}

func TestOnlyTheStatusesTheServerChoosesAreRefusals(t *testing.T) {
	deliberate := []struct {
		status int
		body   string
		why    string
	}{
		{http.StatusNotFound, `{"error":"invalid enrollment token"}`, "a credential that was never valid"},
		{http.StatusGone, `{"error":"token exhausted"}`, "a spent credential"},
		{http.StatusTooManyRequests, `{"error":"rate limit exceeded"}`, "a rate past a ceiling it enforces on purpose"},
	}
	for _, refusal := range deliberate {
		t.Run(refusal.why, func(t *testing.T) {
			err := enrollAgainst(t, refusingServer(t, refusal.status, refusal.body))
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrEnrollmentRefused, refusal.why)
		})
	}
}

func TestAServerThatBrokeIsNotAServerRefusing(t *testing.T) {
	broken := []struct {
		status int
		body   string
		why    string
	}{
		{http.StatusBadRequest, `{"error":"invalid enrollment request"}`, "the harness sent something wrong"},
		{http.StatusInternalServerError, `{"error":"internal"}`, "the server broke"},
		{http.StatusBadGateway, `bad gateway`, "nothing answered behind the edge"},
		{http.StatusServiceUnavailable, `{"error":"request timeout"}`, "the reading a red night actually took"},
	}
	for _, failure := range broken {
		t.Run(failure.why, func(t *testing.T) {
			err := enrollAgainst(t, refusingServer(t, failure.status, failure.body))
			require.Error(t, err)
			assert.NotErrorIs(t, err, ErrEnrollmentRefused, failure.why)
			assert.ErrorIs(t, err, ErrEnrollmentFailed,
				"a server that broke is still a machine that did not get in")
		})
	}
}

func TestARefusalNamesTheStatusItCameBackWith(t *testing.T) {
	err := enrollAgainst(t, refusingServer(t, http.StatusTooManyRequests, `{"error":"rate limit exceeded"}`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "429")
}
