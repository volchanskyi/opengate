package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestThePhaseHandsTheFleetTheGapUntilItsNextStep(t *testing.T) {
	profile := &Profile{
		Name:   "paced",
		Family: "normal",
		Phases: []Phase{{
			Name:            "climb",
			Duration:        Duration{Duration: 100 * time.Second},
			ConnectedAgents: 100,
		}},
	}
	fleet := &recordingFleet{}
	clock := &testClock{now: time.Unix(1_800_000_000, 0)}

	_, err := RunPhasesWatched(profile, fleet, clock, alwaysRoomToRun, unreadTarget)
	require.NoError(t, err)

	require.Len(t, fleet.steps, rampSteps)
	for _, step := range fleet.steps {
		assert.Equal(t, 10*time.Second, step.within,
			"each step has the phase's length divided by the steps to climb in")
	}
}
