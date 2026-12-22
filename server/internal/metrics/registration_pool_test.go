package metrics

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/require"
)

func TestObserveAgentRegistrationRecordsOutcomeAndDuration(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())

	m.ObserveAgentRegistration(RegistrationOK, 12*time.Millisecond)
	m.ObserveAgentRegistration(RegistrationOK, 30*time.Millisecond)
	m.ObserveAgentRegistration(RegistrationError, 900*time.Millisecond)

	require.InDelta(t, 2, testutil.ToFloat64(m.AgentRegistrationsTotal.WithLabelValues(RegistrationOK)), 0)
	require.InDelta(t, 1, testutil.ToFloat64(m.AgentRegistrationsTotal.WithLabelValues(RegistrationError)), 0)
	require.Equal(t, 2, testutil.CollectAndCount(m.AgentRegistrationDuration))
}

func TestAgentRegistrationOutcomesAreExportedFromTheStart(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())

	for _, result := range RegistrationResults() {
		require.InDelta(t, 0, testutil.ToFloat64(m.AgentRegistrationsTotal.WithLabelValues(result)), 0,
			"registration outcome %q must be exported before it first happens", result)
	}
	require.Equal(t, len(RegistrationResults()), testutil.CollectAndCount(m.AgentRegistrationsTotal))
}

func TestDBPoolStatesCoverTheWholePool(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())

	m.SetDBPool(DBPoolStats{Open: 9, Active: 4, Idle: 5, Max: 25})

	require.InDelta(t, 9, testutil.ToFloat64(m.DBPoolConnections.WithLabelValues("open")), 0)
	require.InDelta(t, 4, testutil.ToFloat64(m.DBPoolConnections.WithLabelValues("active")), 0)
	require.InDelta(t, 5, testutil.ToFloat64(m.DBPoolConnections.WithLabelValues("idle")), 0)
	require.InDelta(t, 25, testutil.ToFloat64(m.DBPoolConnections.WithLabelValues("max")), 0)
	require.Equal(t, len(DBPoolStates()), testutil.CollectAndCount(m.DBPoolConnections))
}

func TestDBPoolWaitsAdvanceByDelta(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	var stats atomic.Pointer[DBPoolStats]
	stats.Store(&DBPoolStats{Open: 25, Active: 25, Max: 25, WaitCount: 4, WaitDuration: 200 * time.Millisecond})

	done := make(chan struct{})
	go func() {
		StartDBPoolUpdater(ctx, m, poolStatterFunc(func() DBPoolStats { return *stats.Load() }), time.Millisecond)
		close(done)
	}()

	require.Eventually(t, func() bool {
		return testutil.ToFloat64(m.DBPoolWaitsTotal) == 4 &&
			testutil.ToFloat64(m.DBPoolWaitSecondsTotal) == 0.2
	}, time.Second, 5*time.Millisecond, "first reading contributes the whole running total")

	stats.Store(&DBPoolStats{Open: 25, Active: 25, Max: 25, WaitCount: 9, WaitDuration: 500 * time.Millisecond})
	require.Eventually(t, func() bool {
		return testutil.ToFloat64(m.DBPoolWaitsTotal) == 9 &&
			testutil.ToFloat64(m.DBPoolWaitSecondsTotal) == 0.5
	}, time.Second, 5*time.Millisecond, "a later reading contributes only what is new")

	cancel()
	requireStopped(t, done)
}

func TestDBPoolWaitsIgnoreAPoolThatRestarts(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	var stats atomic.Pointer[DBPoolStats]
	stats.Store(&DBPoolStats{WaitCount: 7, WaitDuration: time.Second})

	go StartDBPoolUpdater(ctx, m, poolStatterFunc(func() DBPoolStats { return *stats.Load() }), time.Millisecond)
	require.Eventually(t, func() bool {
		return testutil.ToFloat64(m.DBPoolWaitsTotal) == 7
	}, time.Second, 5*time.Millisecond)

	stats.Store(&DBPoolStats{WaitCount: 1, WaitDuration: 100 * time.Millisecond})
	require.Never(t, func() bool {
		return testutil.ToFloat64(m.DBPoolWaitsTotal) != 7 ||
			testutil.ToFloat64(m.DBPoolWaitSecondsTotal) != 1
	}, 100*time.Millisecond, 10*time.Millisecond)
}

func TestDBPoolGaugesAreExportedBeforeTheFirstRead(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())

	for _, state := range DBPoolStates() {
		require.InDelta(t, 0, testutil.ToFloat64(m.DBPoolConnections.WithLabelValues(state)), 0)
	}
}

type poolStatterFunc func() DBPoolStats

// requireStopped waits for the updater's goroutine to return once its context ends.
func requireStopped(t *testing.T, done <-chan struct{}) {
	t.Helper()
	require.Eventually(t, func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	}, time.Second, 5*time.Millisecond)
}

func (f poolStatterFunc) PoolStats() DBPoolStats { return f() }

func TestStartDBPoolUpdaterReadsOnceBeforeItsFirstTick(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	StartDBPoolUpdater(ctx, m, poolStatterFunc(func() DBPoolStats {
		return DBPoolStats{Open: 3, Active: 1, Idle: 2, Max: 25}
	}), time.Hour)

	require.InDelta(t, 3, testutil.ToFloat64(m.DBPoolConnections.WithLabelValues("open")), 0)
	require.InDelta(t, 1, testutil.ToFloat64(m.DBPoolConnections.WithLabelValues("active")), 0)
}

func TestStartDBPoolUpdaterStopsOnCancel(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		StartDBPoolUpdater(ctx, m, poolStatterFunc(func() DBPoolStats {
			return DBPoolStats{}
		}), time.Millisecond)
		close(done)
	}()

	cancel()
	requireStopped(t, done)
}

func TestStartDBPoolUpdaterToleratesAnUnwiredSource(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.NotPanics(t, func() {
		StartDBPoolUpdater(ctx, m, nil, time.Hour)
	})
	require.InDelta(t, 0, testutil.ToFloat64(m.DBPoolConnections.WithLabelValues("open")), 0)
}

func TestRegistrationDurationBucketsAreReadableByWhatReadsTheSeries(t *testing.T) {
	buckets := RegistrationDurationBuckets()

	require.NotEmpty(t, buckets)
	require.Equal(t, registrationDurationBuckets, buckets)
	for i := 1; i < len(buckets); i++ {
		require.Greater(t, buckets[i], buckets[i-1], "buckets are in ascending order")
	}

	buckets[0] = -1
	require.NotEqual(t, -1.0, registrationDurationBuckets[0], "the caller gets a copy, not the series' own bounds")
}

// signInsWithin reads the completed sign-ins' histogram as a count at or under each bound.
func signInsWithin(t *testing.T, m *Metrics) map[float64]uint64 {
	t.Helper()
	var reading dto.Metric
	observer := m.AgentRegistrationDuration.WithLabelValues(RegistrationOK)
	require.NoError(t, observer.(prometheus.Metric).Write(&reading))
	within := map[float64]uint64{}
	for _, bucket := range reading.GetHistogram().GetBucket() {
		within[bucket.GetUpperBound()] = bucket.GetCumulativeCount()
	}
	return within
}

func TestASignInJustPastAMillisecondIsToldApartToTheMillisecond(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())

	m.ObserveAgentRegistration(RegistrationOK, 1300*time.Microsecond)
	m.ObserveAgentRegistration(RegistrationOK, 2500*time.Microsecond)

	within := signInsWithin(t, m)
	require.Zero(t, within[0.001], "neither sign-in is inside a millisecond")
	require.EqualValues(t, 1, within[0.002], "a sign-in of 1.3 ms reads inside two milliseconds")
	require.EqualValues(t, 2, within[0.003], "a sign-in of 2.5 ms reads inside three milliseconds")
}

func TestASignInIsTimedUpToTheFleetReturnPromise(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())

	m.ObserveAgentRegistration(RegistrationOK, 100*time.Second)
	m.ObserveAgentRegistration(RegistrationOK, 4*time.Minute)

	within := signInsWithin(t, m)
	require.Zero(t, within[60], "a sign-in past a minute is told apart from one inside it")
	require.EqualValues(t, 1, within[180], "95% of a returning fleet is promised three minutes")
	require.EqualValues(t, 2, within[300], "every machine is promised five, the widest bound")
	buckets := RegistrationDurationBuckets()
	require.Equal(t, 300.0, buckets[len(buckets)-1], "a sign-in slower than the promise reads past the scale")
}
