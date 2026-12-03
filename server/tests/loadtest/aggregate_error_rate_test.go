package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestABundleCarriesEveryMachineSideSeriesALimitNames(t *testing.T) {
	in := measuredRun()
	reading, err := ParseServerRegistration(sampleMetricsPage)
	require.NoError(t, err)
	in.Registration = &reading

	series := observedSeries(buildRunBundle(in))
	for _, want := range []string{"aggregate_error_rate", "connect_p95_ms", "register_p95_ms"} {
		assert.True(t, series[want], "a limit names %s, so the bundle has to carry it", want)
	}
}
