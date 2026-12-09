package integration

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/volchanskyi/opengate/server/internal/agentapi"
	"github.com/volchanskyi/opengate/server/internal/device"
	"github.com/volchanskyi/opengate/server/internal/protocol"
	"github.com/volchanskyi/opengate/server/internal/testutil"
)

// oneSignInAtATime is a processor share whose sign-in line runs one sign-in and holds one more.
const oneSignInAtATime = 1e-6

// signInHold holds every sign-in once armed until released, so the line fills behind the first.
type signInHold struct {
	device.Repository
	armed   atomic.Bool
	entered chan struct{}
	release chan struct{}
}

func (h *signInHold) SignIn(ctx context.Context, d *device.Device, needsFleetSize func(device.OrganizationID) bool,
	beforeCommit func(device.SignIn),
) (device.SignIn, error) {
	if h.armed.Load() {
		h.entered <- struct{}{}
		<-h.release
	}
	return h.Repository.SignIn(ctx, d, needsFleetSize, beforeCommit)
}

func TestCatchUpWaitsWhileAMachineWaitsToSignInAndLiveReadingsGoOn(t *testing.T) {
	hold := &signInHold{entered: make(chan struct{}, 2), release: make(chan struct{})}
	env := newCatchUpEnvTuned(t, func(cfg *agentapi.AgentServerConfig) {
		hold.Repository = cfg.Devices
		cfg.Devices = hold
		cfg.ProcessorShare = oneSignInAtATime
	})
	release := sync.OnceFunc(func() { close(hold.release) })
	t.Cleanup(release)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	site := testutil.SeedSite(t, ctx, env.store)

	back, leave := env.arrive(t, ctx, site.ID,
		protocol.CapHardwareInventory, protocol.CapBackfill, protocol.CapLiveConfirmations)
	defer leave()
	drainRegisterHardwareRequest(t, back)
	sendControl(t, back, &protocol.ControlMessage{Type: protocol.MsgRequestBackfillSlot})
	awaitControl(t, back, protocol.MsgGrantBackfill)

	hold.armed.Store(true)
	_, leaveFirst := env.arrive(t, ctx, site.ID, protocol.CapBackfill)
	defer leaveFirst()
	select {
	case <-hold.entered:
	case <-ctx.Done():
		t.Fatal("the held sign-in never reached the store")
	}
	_, leaveSecond := env.arrive(t, ctx, site.ID, protocol.CapBackfill)
	defer leaveSecond()
	require.Eventually(t, env.srv.MachinesWaiting, 10*time.Second, 10*time.Millisecond,
		"a machine waits behind the held sign-in")

	minute := time.Now().UTC().Truncate(time.Minute).Unix()
	sendControl(t, back, &protocol.ControlMessage{
		Type: protocol.MsgAgentMetricWindow,
		TS:   minute,
		Dims: []protocol.MetricDim{{Name: "cpu.total", Avg: 12.5}},
	})
	assert.Equal(t, minute, awaitControl(t, back, protocol.MsgLiveWindowStored).TS,
		"a live reading is stored while machines wait")

	hour := hourOfReadings(time.Now().UTC().Truncate(time.Minute).Add(-2 * time.Hour))
	sendControl(t, back, hour)
	deferred := awaitControl(t, back, protocol.MsgDeferBackfill)
	assert.Positive(t, deferred.RetryAfterSecs, "the catch-up batch is told when to come back")

	release()
	require.Eventually(t, func() bool { return !env.srv.MachinesWaiting() }, 10*time.Second,
		10*time.Millisecond, "both held machines sign in")
	sendControl(t, back, hour)
	assert.Equal(t, hour.Cursor, awaitControl(t, back, protocol.MsgMetricBackfillAck).Cursor,
		"the batch is stored once nobody waits")
}
