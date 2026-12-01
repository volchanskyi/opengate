package agentapi

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestADiscoveryLineGrantsAPlaceWhileOneIsFree(t *testing.T) {
	t.Parallel()
	line := newDiscoveryLine(2)

	for _, machine := range []*AgentConn{{}, {}} {
		granted, wait := line.ask(machine)
		assert.True(t, granted)
		assert.Zero(t, wait, "a granted machine waits for nothing")
	}
}

func TestAFullDiscoveryLineDefersOneToThirtySecondsAndGrantsOnceAPlaceFrees(t *testing.T) {
	t.Parallel()
	line := newDiscoveryLine(1)
	holder, asker := &AgentConn{}, &AgentConn{}

	granted, _ := line.ask(holder)
	require.True(t, granted)

	granted, wait := line.ask(asker)
	assert.False(t, granted, "every place is taken")
	assert.GreaterOrEqual(t, wait, uint32(1))
	assert.LessOrEqual(t, wait, uint32(30))

	line.release(holder)
	granted, _ = line.ask(asker)
	assert.True(t, granted, "the freed place goes to the next machine to ask")
}

func TestAMachineHoldingAPlaceIsGrantedAgainWithoutTakingASecond(t *testing.T) {
	t.Parallel()
	line := newDiscoveryLine(2)
	holder := &AgentConn{}

	for range 3 {
		granted, _ := line.ask(holder)
		require.True(t, granted)
	}
	granted, _ := line.ask(&AgentConn{})
	assert.True(t, granted, "a holder asking again keeps its one place")

	line.release(holder)
	granted, _ = line.ask(&AgentConn{})
	assert.True(t, granted, "one release frees the holder's place however often it asked")
}

func TestAPlaceUnusedSixtySecondsAfterItsGrantGoesToTheNextAsker(t *testing.T) {
	t.Parallel()
	line := newDiscoveryLine(1)
	clock := time.Unix(1_700_000_000, 0)
	line.now = func() time.Time { return clock }
	holder, asker, third := &AgentConn{}, &AgentConn{}, &AgentConn{}

	granted, _ := line.ask(holder)
	require.True(t, granted)

	clock = clock.Add(59 * time.Second)
	granted, _ = line.ask(asker)
	assert.False(t, granted, "a place 59 s after its grant is still the holder's")

	clock = clock.Add(time.Second)
	granted, _ = line.ask(asker)
	assert.True(t, granted, "a place unused 60 s after its grant goes to the next asker")
	assert.False(t, line.use(holder), "a list arriving after its place lapsed has no place")

	require.True(t, line.use(asker))
	clock = clock.Add(10 * time.Minute)
	granted, _ = line.ask(third)
	assert.False(t, granted, "a place whose list is being stored never lapses")
}

func TestReleasingAPlaceTheMachineNeverHeldFreesNothing(t *testing.T) {
	t.Parallel()
	line := newDiscoveryLine(1)

	granted, _ := line.ask(&AgentConn{})
	require.True(t, granted)

	line.release(&AgentConn{})
	granted, _ = line.ask(&AgentConn{})
	assert.False(t, granted, "a machine leaving without a place leaves the holder's place taken")
}

func TestADiscoveryLineNeverGrantsMorePlacesThanItHas(t *testing.T) {
	t.Parallel()
	line := newDiscoveryLine(3)
	var granted atomic.Int32
	var wg sync.WaitGroup

	for range 64 {
		wg.Go(func() {
			if ok, _ := line.ask(&AgentConn{}); ok {
				granted.Add(1)
			}
		})
	}
	wg.Wait()

	assert.Equal(t, int32(3), granted.Load())
}

func TestADeferredMachineIsToldToAskAgainWithinOneToThirtySeconds(t *testing.T) {
	t.Parallel()

	seen := map[uint32]bool{}
	for range 2000 {
		wait := discoveryWait()
		require.GreaterOrEqual(t, wait, uint32(1), "a wait of nought sends the machine straight back")
		require.LessOrEqual(t, wait, uint32(30))
		seen[wait] = true
	}
	assert.Len(t, seen, 30, "every whole second from one to thirty is drawn")
}
