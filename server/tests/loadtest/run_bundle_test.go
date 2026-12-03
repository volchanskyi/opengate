package main

import (
	"errors"

	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// harnessResults is two arrivals, each carrying the registration moment, and one failed dial.
func harnessResults() []agentResult {
	start := time.Date(2026, 8, 21, 2, 0, 0, 0, time.UTC)
	return []agentResult{
		{connectDur: 10 * time.Millisecond, handshakeDur: 20 * time.Millisecond,
			registerDur: 5 * time.Millisecond, arrivedAt: start.Add(35 * time.Millisecond)},
		{connectDur: 12 * time.Millisecond, handshakeDur: 22 * time.Millisecond,
			registerDur: 6 * time.Millisecond, arrivedAt: start.Add(40 * time.Millisecond)},
		{err: errors.New("dial: timeout")},
	}
}

func TestABundleCarriesTheServersOwnRegistrationFigure(t *testing.T) {
	in := runBundleInputs{
		Results:    harnessResults(),
		StartedAt:  time.Date(2026, 8, 21, 2, 0, 0, 0, time.UTC),
		Total:      3 * time.Second,
		AgentCount: 3,
		Target:     "opengate-staging-server:9090",
	}
	reading, err := ParseServerRegistration(sampleMetricsPage)
	require.NoError(t, err)
	in.Registration = &reading

	bundle := buildRunBundle(in)
	series := observedSeries(bundle)
	assert.True(t, series["register_p95_ms"])
	assert.True(t, series["register_p50_ms"])
	assert.True(t, series["db_pool_in_use"])
	assert.True(t, series["register_rejected"])
}

func observedSeries(bundle *Bundle) map[string]bool {
	series := map[string]bool{}
	for _, observation := range bundle.Observations {
		series[observation.Series] = true
	}
	return series
}
