package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/volchanskyi/opengate/server/internal/protocol"
)

func arrived(at time.Time) agentResult {
	return agentResult{connectDur: time.Millisecond, arrivedAt: at}
}

func severed(at time.Time) agentResult {
	return agentResult{connectDur: time.Millisecond, arrivedAt: at, err: ErrHeldPeerGone}
}

func unreachable() agentResult {
	return agentResult{err: errors.New("dial: no route while the link is dark")}
}

func TestAMachineNotAskedToPersistLeavesWhenItsConnectionBreaks(t *testing.T) {
	calls := 0
	res := persistThrough(context.Background(), loadOptions{}, func(context.Context) agentResult {
		calls++
		return severed(time.Now())
	})

	assert.Equal(t, 1, calls, "a machine that was not asked to persist dials once")
	assert.ErrorIs(t, res.err, ErrHeldPeerGone, "and the severance is what it reports")
	assert.Zero(t, res.redials)
	assert.Zero(t, res.reconnected)
}

func TestAMachineThatNeverArrivedDialsOnceMore(t *testing.T) {
	calls := 0
	res := persistThrough(context.Background(), loadOptions{}, func(context.Context) agentResult {
		calls++
		if calls == 1 {
			return unreachable()
		}
		return arrived(time.Now())
	})

	assert.Equal(t, 2, calls, "a failed first dial is retried once, as an agent does")
	assert.NoError(t, res.err, "the retry that arrived is what counts")
	assert.Equal(t, 1, res.retried, "and the retry is reported")
}

func TestAMachineWhoseRetryFailsTooIsAFailure(t *testing.T) {
	calls := 0
	res := persistThrough(context.Background(), loadOptions{}, func(context.Context) agentResult {
		calls++
		return unreachable()
	})

	assert.Equal(t, 2, calls, "one retry and no more")
	assert.Error(t, res.err)
	assert.Equal(t, 1, res.retried)
}

func TestRetriedFirstDialsAreReported(t *testing.T) {
	results := []agentResult{arrived(time.Now()), {retried: 1, arrivedAt: time.Now()}, {retried: 1, err: errors.New("x")}}

	assert.Equal(t, 2, retriedFirstDials(results))
}

func TestAPersistentMachineComesBackAfterASeverance(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	calls := 0
	res := persistThrough(ctx, loadOptions{reconnect: true}, func(context.Context) agentResult {
		calls++
		if calls == 1 {
			return severed(time.Now())
		}
		return arrived(time.Now())
	})

	assert.Equal(t, 2, calls)
	assert.NoError(t, res.err, "a machine that came back and held is not a failure")
	assert.Equal(t, 1, res.redials)
	assert.Equal(t, 1, res.reconnected, "the run's verdict says the herd was severed once")
}

func TestAPersistentMachineReportsASeveranceItNeverRecoveredFrom(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()

	first := true
	res := persistThrough(ctx, loadOptions{reconnect: true}, func(context.Context) agentResult {
		if first {
			first = false
			return severed(time.Now())
		}
		return unreachable()
	})

	assert.Error(t, res.err, "the machine was away when the run ended, and says so")
	assert.Zero(t, res.reconnected, "it never came back")
	assert.Positive(t, res.redials, "it did keep trying")
	assert.Error(t, ctx.Err(), "the run wound down while the machine was away")
}

func TestThePersistentMachineKeepsItsFirstArrival(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	first := time.Now()
	calls := 0
	res := persistThrough(ctx, loadOptions{reconnect: true}, func(context.Context) agentResult {
		calls++
		if calls == 1 {
			return severed(first)
		}
		return arrived(first.Add(5 * time.Minute))
	})

	assert.Equal(t, first, res.arrivedAt, "the arrival is the first one, not the return")
}

// deferThenGrant answers the slot request with n deferrals, then a grant, then acks every batch.
func deferThenGrant(t *testing.T, codec *protocol.Codec, deferrals, batches int) *pipeStream {
	t.Helper()
	var replies bytes.Buffer
	for i := 0; i < deferrals; i++ {
		writeControl(t, codec, &replies, &protocol.ControlMessage{
			Type: protocol.MsgDeferBackfill, RetryAfterSecs: 0,
		})
	}
	writeControl(t, codec, &replies, &protocol.ControlMessage{Type: protocol.MsgGrantBackfill})
	for i := 0; i < batches; i++ {
		writeControl(t, codec, &replies, &protocol.ControlMessage{Type: protocol.MsgMetricBackfillAck})
	}
	return &pipeStream{r: &replies, w: &bytes.Buffer{}}
}

func TestADeferredMachineAsksAgainWhenItIsPersistent(t *testing.T) {
	codec := &protocol.Codec{}
	stream := deferThenGrant(t, codec, 2, 3)

	sent, err := drainBackfill(context.Background(), codec, stream,
		loadOptions{backfillBatches: 3, backfillSamplesPerBatch: 10, retryDeferred: true})

	require.NoError(t, err)
	assert.Equal(t, 3, sent, "the machine waited its turn and then caught up")
}

func TestADeferredMachineShedsLoadWhenItIsNot(t *testing.T) {
	codec := &protocol.Codec{}
	stream := deferThenGrant(t, codec, 1, 3)

	sent, err := drainBackfill(context.Background(), codec, stream,
		loadOptions{backfillBatches: 3, backfillSamplesPerBatch: 10})

	require.NoError(t, err)
	assert.Zero(t, sent, "one deferral ends the drain when the machine is not persistent")
}

func TestAPersistentMachineStopsAskingEventually(t *testing.T) {
	codec := &protocol.Codec{}
	var replies bytes.Buffer
	for i := 0; i < maxDeferrals+5; i++ {
		writeControl(t, codec, &replies, &protocol.ControlMessage{
			Type: protocol.MsgDeferBackfill, RetryAfterSecs: 0,
		})
	}
	stream := &pipeStream{r: &replies, w: &bytes.Buffer{}}

	sent, err := drainBackfill(context.Background(), codec, stream,
		loadOptions{backfillBatches: 3, backfillSamplesPerBatch: 10, retryDeferred: true})

	require.NoError(t, err)
	assert.Zero(t, sent)
}

func TestADeferredMachineStopsAskingWhenTheRunWindsDown(t *testing.T) {
	codec := &protocol.Codec{}
	var replies bytes.Buffer
	for i := 0; i < 3; i++ {
		writeControl(t, codec, &replies, &protocol.ControlMessage{
			Type: protocol.MsgDeferBackfill, RetryAfterSecs: 30,
		})
	}
	stream := &pipeStream{r: &replies, w: &bytes.Buffer{}}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	started := time.Now()
	sent, err := drainBackfill(ctx, codec, stream,
		loadOptions{backfillBatches: 3, backfillSamplesPerBatch: 10, retryDeferred: true})

	require.NoError(t, err)
	assert.Zero(t, sent)
	assert.Less(t, time.Since(started), 5*time.Second,
		"a cancelled run does not sit out the server's retry time")
}

func TestMachineNamesCarryTheRunsOwnPrefix(t *testing.T) {
	agents := planAgents(4, 2, "netdrill-fleet")

	names := make([]string, len(agents))
	for i, a := range agents {
		names[i] = a.hostname
	}
	assert.Equal(t, []string{
		"netdrill-fleet-t0-a0", "netdrill-fleet-t1-a1",
		"netdrill-fleet-t0-a2", "netdrill-fleet-t1-a3",
	}, names)
}

func TestDefaultMachineNamesAreUnchanged(t *testing.T) {
	agents := planAgents(2, 1, defaultHostnamePrefix)

	assert.Equal(t, "soak-t0-a0", agents[0].hostname)
	assert.Equal(t, "soak-t0-a1", agents[1].hostname)
}

func TestErrHeldPeerGoneSurvivesWrapping(t *testing.T) {
	wrapped := fmt.Errorf("hold open: %w", ErrHeldPeerGone)
	assert.True(t, errors.Is(wrapped, ErrHeldPeerGone))
}

// toldToComeBackAfter is a dial the server's full line answered with a wait.
func toldToComeBackAfter(wait time.Duration) agentResult {
	return agentResult{connectDur: time.Millisecond, err: &toldToComeBack{wait: wait}}
}

func TestAMachineToldToComeBackLaterDialsAgainAfterTheWaitUntilItArrives(t *testing.T) {
	var dials []time.Time
	res := persistThrough(context.Background(), loadOptions{}, func(context.Context) agentResult {
		dials = append(dials, time.Now())
		if len(dials) <= 2 {
			return toldToComeBackAfter(50 * time.Millisecond)
		}
		return arrived(time.Now())
	})

	require.Len(t, dials, 3, "a machine not asked to persist still comes back each time it is told")
	assert.NoError(t, res.err)
	assert.Equal(t, 2, res.toldToComeBack)
	assert.Zero(t, res.retried, "a come-back is no failed dial")
	assert.GreaterOrEqual(t, dials[1].Sub(dials[0]), 50*time.Millisecond, "the wait is kept")
}

func TestAPersistentMachineToldToComeBackLaterCountsItApartFromRedials(t *testing.T) {
	calls := 0
	res := persistThrough(context.Background(), loadOptions{reconnect: true}, func(context.Context) agentResult {
		calls++
		switch calls {
		case 1:
			return severed(time.Now())
		case 2:
			return toldToComeBackAfter(10 * time.Millisecond)
		default:
			return arrived(time.Now())
		}
	})

	assert.Equal(t, 3, calls)
	assert.NoError(t, res.err)
	assert.Equal(t, 1, res.toldToComeBack)
	assert.Equal(t, 1, res.reconnected)
}

func TestTheBundleCountsMachinesToldToComeBackLater(t *testing.T) {
	bundle := buildRunBundle(runBundleInputs{
		Results:    []agentResult{{toldToComeBack: 2}, {}, {toldToComeBack: 1}},
		StartedAt:  time.Now().Add(-time.Minute),
		Total:      time.Minute,
		AgentCount: 3,
		Target:     "127.0.0.1:9090",
	})

	assert.Equal(t, 3.0, observationValue(t, bundle, "told_to_come_back_later"))
}
