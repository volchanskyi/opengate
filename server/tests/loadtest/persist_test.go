package main

import (
	"context"
	"errors"

	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
