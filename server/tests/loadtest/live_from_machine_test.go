package main

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/volchanskyi/opengate/server/internal/protocol"
)

// windowDue is the second a test's live window was due to leave.
var windowDue = time.Unix(1_763_000_040, 0)

// countedWindows is one connection's windows counting into a tally of their own.
func countedWindows() (*liveTally, *liveWindows) {
	tally := &liveTally{}
	return tally, newLiveWindows(tally)
}

func TestAWindowAnsweredSixSecondsLateCountsAsLate(t *testing.T) {
	t.Parallel()
	tally, windows := countedWindows()

	windows.sent(windowDue.Unix())
	windows.confirmed(windowDue.Unix(), windowDue.Add(6*time.Second))

	assert.Equal(t, &LiveFromMachine{Sent: 1, Confirmed: 1, WithinFiveSeconds: 0}, tally.count())
}

func TestAWindowAnsweredWithinFiveSecondsCountsOnTime(t *testing.T) {
	t.Parallel()
	tally, windows := countedWindows()

	windows.sent(windowDue.Unix())
	windows.confirmed(windowDue.Unix(), windowDue.Add(5*time.Second))

	assert.Equal(t, &LiveFromMachine{Sent: 1, Confirmed: 1, WithinFiveSeconds: 1}, tally.count())
}

func TestAWindowNeverAnsweredIsAMissOnceItsAnswerWasDue(t *testing.T) {
	t.Parallel()
	tally, windows := countedWindows()
	windows.sent(windowDue.Unix())
	windows.sent(windowDue.Add(time.Minute).Unix())

	windows.close(windowDue.Add(time.Minute + 2*time.Second))

	assert.Equal(t, &LiveFromMachine{Sent: 1}, tally.count(),
		"the window still within its 5 s when the machine left is no part of the count")
}

func TestAWindowDueInTheReturnAndAnsweredInTheInventoryCountsInTheReturn(t *testing.T) {
	t.Parallel()
	tally, windows := countedWindows()
	start := windowDue.Add(-28 * time.Second)
	tally.enter("return", start)
	windows.sent(windowDue.Unix())

	tally.enter("inventory", start.Add(30*time.Second))
	windows.confirmed(windowDue.Unix(), windowDue.Add(4*time.Second))

	assert.Equal(t, []LivePhaseCount{
		{Phase: "return", Sent: 1, Confirmed: 1, WithinFiveSeconds: 1},
		{Phase: "inventory"},
	}, tally.count().Phases)
}

func TestAConfirmationOfAWindowNotSentCountsNothing(t *testing.T) {
	t.Parallel()
	tally, windows := countedWindows()

	windows.confirmed(windowDue.Unix(), windowDue.Add(time.Second))

	assert.Nil(t, tally.count(), "a run that counted no window reports none")
}

func TestAHeldMachineStampsEachWindowWithTheSecondItWasDueAndSendsTheMissedOnesInOrder(t *testing.T) {
	t.Parallel()
	stream := &deadlineBuffer{in: &bytes.Buffer{}, out: &bytes.Buffer{}}
	started := time.Now()

	require.NoError(t, holdOpen(context.Background(), &protocol.Codec{}, stream,
		loadOptions{holdFor: 250 * time.Millisecond, liveEvery: 50 * time.Millisecond, live: &liveTally{}}))

	var stamps []int64
	for _, msg := range sentFrames(t, stream.out) {
		if msg.Type == protocol.MsgAgentMetricWindow {
			stamps = append(stamps, msg.TS)
		}
	}
	require.NotEmpty(t, stamps)
	for i, ts := range stamps {
		assert.GreaterOrEqual(t, ts, started.Unix()-60, "window %d carries a second of this run", i)
		if i > 0 {
			assert.GreaterOrEqual(t, ts, stamps[i-1], "windows go in the order they were due")
		}
	}
}

func TestAMachineSendingLiveWindowsReadsTheirConfirmations(t *testing.T) {
	t.Parallel()

	assert.Contains(t, agentCapabilities(loadOptions{liveEvery: time.Minute}), protocol.CapLiveConfirmations)
}
