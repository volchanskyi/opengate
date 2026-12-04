package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// targetPage is an exposition carrying the four process families, the fleet count and extras.
func targetPage(goroutines, resident, fds, start string) string {
	return targetPageHolding(goroutines, resident, fds, start, "500")
}

// targetPageHolding is the same page with the fleet count set.
func targetPageHolding(goroutines, resident, fds, start, agents string) string {
	page := targetPageWithoutFleetCount(goroutines, resident, fds, start)
	if agents != "" {
		page += "opengate_agents_connected " + agents + "\n"
	}
	return page
}

// targetPageWithoutFleetCount is a page carrying every family except the fleet count.
func targetPageWithoutFleetCount(goroutines, resident, fds, start string) string {
	return "# HELP go_goroutines Number of goroutines that currently exist.\n" +
		"# TYPE go_goroutines gauge\n" +
		"go_goroutines " + goroutines + "\n" +
		"opengate_relay_active_sessions 0\n" +
		"process_resident_memory_bytes " + resident + "\n" +
		"process_open_fds " + fds + "\n" +
		"process_start_time_seconds " + start + "\n" +
		"process_max_fds 1.048576e+06\n" +
		"# TYPE opengate_process_instance_info gauge\n" +
		`opengate_process_instance_info{instance_id="` + targetInstance + `"} 1` + "\n"
}

// targetInstance is the ID the fake target names its one start by.
const targetInstance = "W4ZQ7KXN2M5PCR3TBV6YHJ8DFG"

func TestParseTargetHealthReadsTheFourProcessFamilies(t *testing.T) {
	t.Parallel()

	health := ParseTargetHealth(targetPage("7455", "3.6083e+08", "17", "1.7566e+09"))

	require.True(t, health.Read, "a page carrying the families is a reading")
	assert.Equal(t, 7455.0, health.Goroutines)
	assert.Equal(t, 3.6083e+08, health.ResidentBytes)
	assert.Equal(t, 17.0, health.OpenFDs)
	assert.Equal(t, targetInstance, health.InstanceID)
}

func TestParseTargetHealthDoesNotReadAnAbsentPageAsZero(t *testing.T) {
	t.Parallel()

	health := ParseTargetHealth("<!doctype html><html><body>the single-page application</body></html>")

	assert.False(t, health.Read, "a page with no process families is not a reading")
}

func TestTargetConservationReadsAClockStepUnderOneProcessAsNoRestart(t *testing.T) {
	t.Parallel()

	start := ParseTargetHealth(targetPage("29", "3.0e+07", "17", "1.75600000000e+09"))
	stepped := ParseTargetHealth(targetPage("31", "3.1e+07", "17", "1.75599999941e+09"))

	same := TargetConservation{Start: start, End: stepped, Operations: 100}
	assert.False(t, same.Restarted(), "a start time moved by the host clock is the same process")
	assert.False(t, same.Unidentified())
}

func TestParseTargetHealthReadsTheServersOwnFleetCount(t *testing.T) {
	t.Parallel()

	health := ParseTargetHealth(targetPageHolding("1530", "3.6083e+08", "18", "1.7566e+09", "500"))

	require.NotNil(t, health.AgentsConnected, "a page carrying the count is a reading of it")
	assert.Equal(t, 500.0, *health.AgentsConnected)
}

func TestParseTargetHealthLeavesAnAbsentFleetCountAbsent(t *testing.T) {
	t.Parallel()

	health := ParseTargetHealth(targetPageWithoutFleetCount("1530", "3.6083e+08", "18", "1.7566e+09"))

	require.True(t, health.Read, "the page answered")
	assert.Nil(t, health.AgentsConnected, "a count nobody published is not a count of nought")
}
