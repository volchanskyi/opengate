package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/volchanskyi/opengate/server/internal/protocol"
)

func TestTheBurstProfileHoldsTheNightToBothCases(t *testing.T) {
	p, err := LoadProfile("../../../load/profiles/burst.yaml")
	require.NoError(t, err)

	assert.Equal(t, FamilySpike, p.Family)
	assert.Equal(t, EnvRunner, p.Environment)
	require.Len(t, p.Phases, 2)
	back, inventory := p.Phases[0], p.Phases[1]
	assert.Equal(t, 4000, back.ConnectedAgents, "one server's ceiling of machines returns")
	assert.LessOrEqual(t, back.Duration.Duration, 30*time.Second, "at once, as after a release restart")
	assert.InDelta(t, 1, back.OperatorArrivalsPerSecond, 0, "while technicians open a log page a second")
	assert.True(t, back.Measured, "the night's technician times are read over the return")
	assert.Equal(t, protocol.MaxMachineMessageBytes, inventory.InventoryBytes,
		"then every machine sends a message at the server's ceiling")
	assert.Equal(t, 40*time.Minute, inventory.Duration.Duration,
		"and the phase lasts long enough to see every inventory stored")
	assert.False(t, inventory.Measured, "the inventory is judged on its own counts")

	blocking := map[string]Gate{}
	for _, gate := range p.Gates {
		if gate.Blocking {
			blocking[gate.Measurement()] = gate
		}
	}
	for measurement, ceiling := range map[string]float64{
		"quic/quic-agents/aggregate|error_rate":          0,
		"quic/online/return|online_all_seconds":          300,
		"k6/journeys/log-page|latency_max_ms":            30000,
		"quic/inventory/inventory|inventory_all_seconds": 1020,
	} {
		gate, held := blocking[measurement]
		require.Truef(t, held, "%s fails the night", measurement)
		require.NotNil(t, gate.Max, measurement)
		assert.InDelta(t, ceiling, *gate.Max, 0, measurement)
	}
	assert.Less(t, 1020.0, inventory.Duration.Seconds(), "the promise falls inside the phase")
	for measurement, floor := range map[string]float64{
		"k6/journeys/log-page|requests":             28,
		"quic/inventory/inventory|inventory_sent":   4000,
		"quic/inventory/inventory|inventory_stored": 4000,
		"catchup/live/drain|within_5s_share":        0.985,
	} {
		gate, held := blocking[measurement]
		require.Truef(t, held, "%s fails the night", measurement)
		require.NotNil(t, gate.Min, measurement)
		assert.InDelta(t, floor, *gate.Min, 0, measurement)
	}
	rate := burstGate(t, p, "quic/online/return|sign_ins_per_second")
	assert.False(t, rate.Blocking, "the burst reports the rate and the catch-up night holds it")
	require.NotNil(t, rate.Min, "thirty returning machines a second")
	assert.InDelta(t, 30, *rate.Min, 0)
}

func burstGate(t *testing.T, p *Profile, measurement string) Gate {
	t.Helper()
	for _, gate := range p.Gates {
		if gate.Measurement() == measurement {
			return gate
		}
	}
	t.Fatalf("the burst holds no limit on %s", measurement)
	return Gate{}
}
