package main

import (
	"fmt"
	"os"

	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tightSafety() Safety {
	return Safety{MaxNodeCPUPercent: 85, MaxNodeMemoryPercent: 90, MaxErrorRate: 0.01}
}

func requireRefusalNaming(t *testing.T, err error, parts ...string) {
	t.Helper()
	require.Error(t, err)
	for _, part := range parts {
		assert.Contains(t, err.Error(), part)
	}
}

func runThreePhasesUnder(read SafetyReader) (*recordingFleet, []PhaseResult, error) {
	fleet := &recordingFleet{}
	clock := &testClock{now: time.Unix(1_800_000_000, 0)}
	results, err := RunPhasesWatched(threePhaseProfile(), fleet, clock, read, unreadTarget)
	return fleet, results, err
}

func steadyNode(cpu, memory float64) SafetyReader {
	return func() NodeReading {
		return NodeReading{Measured: true, CPUPercent: cpu, MemoryPercent: memory}
	}
}

func TestTheSequencerStopsWhenTheNodeRunsOutOfRoom(t *testing.T) {
	readings := 0
	safe := func() NodeReading {
		readings++
		if readings > 3 {
			return NodeReading{Measured: true, CPUPercent: 20, MemoryPercent: 99}
		}
		return NodeReading{Measured: true, CPUPercent: 20, MemoryPercent: 40}
	}

	_, _, err := runThreePhasesUnder(safe)
	requireRefusalNaming(t, err, "memory")
}

func TestTheSequencerWillNotStartOnANodeProductionIsAlreadyFilling(t *testing.T) {
	fleet, _, err := runThreePhasesUnder(steadyNode(99, 40))
	requireRefusalNaming(t, err, "processor")
	assert.Contains(t, err.Error(), "before phase", "the answer is only about the neighbour before the run offers anything")
	assert.Empty(t, fleet.steps, "nothing was offered")
}

func TestTheSequencerCarriesOnThroughTheBusynessItIsCausing(t *testing.T) {
	readings := 0
	safe := func() NodeReading {
		readings++
		// Quiet before the walk, then fully committed by the run's own load.
		if readings > 1 {
			return NodeReading{Measured: true, CPUPercent: 190, MemoryPercent: 40}
		}
		return NodeReading{Measured: true, CPUPercent: 20, MemoryPercent: 40}
	}

	_, results, err := runThreePhasesUnder(safe)
	require.NoError(t, err)
	assert.Len(t, results, 3)
}

func TestTheSequencerRunsToTheEndWhileTheNodeHolds(t *testing.T) {
	_, results, err := runThreePhasesUnder(steadyNode(20, 40))
	require.NoError(t, err)
	assert.Len(t, results, 3)
}

// statLine is the first line of /proc/stat with the given user, system, idle, iowait and steal
// ticks, the other fields zero.
func statLine(user, system, idle, iowait, steal uint64) string {
	return fmt.Sprintf("cpu  %d 0 %d %d %d 0 0 %d 0 0\ncpu0 1 2 3 4 5 6 7 8 9 10\n",
		user, system, idle, iowait, steal)
}

// statSequence serves /proc/stat readings in order, failing past the last.
func statSequence(raws ...string) func() (string, error) {
	next := 0
	return func() (string, error) {
		if next >= len(raws) {
			return "", os.ErrNotExist
		}
		next++
		return raws[next-1], nil
	}
}

func TestTheGuestReadingFirstSpansTenSecondsThenTheGapSinceItsLast(t *testing.T) {
	clock := &testClock{now: time.Unix(1_800_000_000, 0)}
	began := clock.now
	read := busyShareReading(clock, statSequence(
		statLine(0, 0, 0, 0, 0), statLine(30, 30, 40, 0, 0), statLine(40, 40, 160, 0, 0)))

	busy, ok := read()
	require.True(t, ok)
	assert.InDelta(t, 60, busy, 0.01)
	assert.Equal(t, 10*time.Second, clock.now.Sub(began), "the first reading covers ten seconds")

	clock.Sleep(3 * time.Second)
	busy, ok = read()
	require.True(t, ok)
	assert.InDelta(t, 14.29, busy, 0.01, "the second covers the time since the first")
	assert.Equal(t, 13*time.Second, clock.now.Sub(began), "and a gap past a second waits for nothing")
}

// statFollowingTheClock serves /proc/stat as the kernel keeps it: a hundred ticks a second shared
// between work and idle, so the counters stand still while no time passes.
func statFollowingTheClock(clock *testClock, busyShare float64) func() (string, error) {
	start := clock.now
	return func() (string, error) {
		ticks := uint64(clock.now.Sub(start) / (10 * time.Millisecond))
		busy := uint64(float64(ticks) * busyShare)
		return statLine(busy, 0, ticks-busy, 0, 0), nil
	}
}

func TestTwoGuestReadingsTakenBackToBackAreBothMeasured(t *testing.T) {
	clock := &testClock{now: time.Unix(1_800_000_000, 0)}
	read := busyShareReading(clock, statFollowingTheClock(clock, 0.25))

	busy, ok := read()
	require.True(t, ok)
	assert.InDelta(t, 25, busy, 0.01)

	before := clock.now
	busy, ok = read()
	require.True(t, ok, "a reading asked for at once still covers time the counters moved over")
	assert.InDelta(t, 25, busy, 0.01)
	assert.Equal(t, time.Second, clock.now.Sub(before), "it waits out one second since the last")
}

func TestAWalkOnAGuestNodePassesEveryPhaseBoundary(t *testing.T) {
	profile := threePhaseProfile()
	// Only the processor ceiling holds, so the host's own memory and disk cannot decide the test.
	profile.Safety = Safety{MaxNodeCPUPercent: 85}
	clock := &testClock{now: time.Unix(1_800_000_000, 0)}
	measure := busyShareReading(clock, statFollowingTheClock(clock, 0.2))

	results, err := RunPhasesWatched(profile, &recordingFleet{}, clock,
		func() NodeReading { return readNode(measure) }, unreadTarget)
	require.NoError(t, err)
	assert.Len(t, results, 3)
}
