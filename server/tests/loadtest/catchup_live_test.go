package main

import (
	"bytes"

	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/volchanskyi/opengate/server/internal/protocol"
)

// ingestPage is the server's own account of its live readings, as its metrics page prints it.
func ingestPage(received, stored, withinFive float64) string {
	return fmt.Sprintf(`# HELP opengate_ingest_readings_received_total Readings handed to the numeric writer, by class.
opengate_ingest_readings_received_total{class="live"} %g
opengate_ingest_readings_received_total{class="catch_up"} 99999
opengate_ingest_readings_total{class="live",outcome="stored"} %g
opengate_ingest_readings_total{class="live",outcome="queue_full"} 3
opengate_ingest_acceptance_seconds_bucket{class="live",le="4"} 1
opengate_ingest_acceptance_seconds_bucket{class="live",le="5"} %g
opengate_ingest_acceptance_seconds_bucket{class="catch_up",le="5"} 77777
`, received, stored, withinFive)
}

func TestTheLiveAcceptanceIsTheServersOwnCountWithDropsAsMisses(t *testing.T) {
	before, err := ParseLiveAcceptance(ingestPage(100, 90, 80))
	require.NoError(t, err)
	after, err := ParseLiveAcceptance(ingestPage(10_100, 10_040, 9_980))
	require.NoError(t, err)

	run := after.Since(before)

	assert.Equal(t, LiveAcceptance{Received: 10_000, Stored: 9_950, WithinFiveSeconds: 9_900}, run)
	assert.InDelta(t, 0.99, run.Share(), 1e-9, "a dropped reading counts against the promise")
	assert.Zero(t, LiveAcceptance{}.Share(), "a run that received nothing kept no promise")
}

func TestAPageWithoutTheWritersMetricIsRefused(t *testing.T) {
	_, err := ParseLiveAcceptance("opengate_http_requests_total 4\n")
	require.Error(t, err)
}

func TestALiveConfirmationIsCounted(t *testing.T) {
	tally := &catchUpTally{}
	opts := loadOptions{catchUp: tally}
	require.NoError(t, answerHeldFrame(&protocol.Codec{}, &bytes.Buffer{},
		&protocol.ControlMessage{Type: protocol.MsgLiveWindowStored, TS: 1_763_000_040}, opts))
	writeControlTallyBatch(tally)
	assert.Equal(t, int64(1), tally.count().LiveConfirmed)
}

// writeControlTallyBatch records one stored batch, so the tally reports beside the confirmation.
func writeControlTallyBatch(tally *catchUpTally) { tally.record(batchStored) }
