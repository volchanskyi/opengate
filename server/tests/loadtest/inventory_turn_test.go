package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// askingTurn is a machine with an inventory called whose request for a turn went at now.
func askingTurn(t *testing.T, now time.Time) (*inventoryCall, *inventoryTurn) {
	t.Helper()
	call := &inventoryCall{}
	call.call(1024)
	turn := &inventoryTurn{call: call}
	require.True(t, turn.due(now))
	return call, turn
}

func TestAMachineAsksForATurnOnceACallIsDueAndSendsOnTheGrant(t *testing.T) {
	call := &inventoryCall{}
	turn := &inventoryTurn{call: call}
	now := time.Now()

	assert.False(t, turn.due(now), "no call, no turn")

	call.call(1024)
	require.True(t, turn.due(now))
	assert.False(t, turn.due(now), "one request is out at a time")

	payload := turn.granted()
	require.NotEmpty(t, payload, "the grant sends the called inventory")
	assert.Nil(t, turn.granted(), "a second grant sends nothing more")
	assert.False(t, turn.due(now), "a sent list waits for its answer")
	assert.Equal(t, int64(1), call.turns.granted.Load())
}

func TestADeferredMachineAsksAgainOnceItsWaitIsOver(t *testing.T) {
	now := time.Now()
	call, turn := askingTurn(t, now)

	turn.deferred(7, now)

	assert.Equal(t, 7*time.Second, turn.until(now))
	assert.False(t, turn.due(now.Add(6*time.Second)))
	assert.True(t, turn.due(now.Add(7*time.Second)))
	assert.Equal(t, time.Duration(0), turn.until(now.Add(7*time.Second)), "nothing is deferred")
	assert.Equal(t, int64(1), call.turns.deferred.Load())
}

func TestAStoredListSettlesTheMachineUntilTheNextCall(t *testing.T) {
	now := time.Now()
	call, turn := askingTurn(t, now)
	require.NotNil(t, turn.granted())

	turn.stored()

	assert.False(t, turn.due(now), "the call is answered")
	assert.Equal(t, int64(1), call.turns.settled.Load(), "its last answer is stored")
	call.call(1024)
	assert.True(t, turn.due(now), "a new call asks again")
}

func TestASendAgainAsksForAnotherTurnWithTheSameList(t *testing.T) {
	now := time.Now()
	call, turn := askingTurn(t, now)
	first := turn.granted()

	turn.sendAgain()

	require.True(t, turn.due(now), "the list goes again")
	assert.Equal(t, first, turn.granted())
	assert.Equal(t, int64(1), call.turns.resent.Load())
}

func TestASendAgainWithNoCallMadeSendsNothing(t *testing.T) {
	call := &inventoryCall{}
	turn := &inventoryTurn{call: call}

	turn.sendAgain()

	assert.False(t, turn.due(time.Now()), "a machine with no list called has none to send")
}

func TestAMachineInARunWithNoInventoryNeverAsks(t *testing.T) {
	turn := &inventoryTurn{}

	assert.False(t, turn.due(time.Now()))
	assert.Nil(t, turn.granted())
	turn.stored()
	turn.sendAgain()
}

func TestTheTurnTallyNamesEveryAnswer(t *testing.T) {
	call := &inventoryCall{}
	call.turns.granted.Store(4)
	call.turns.deferred.Store(9)
	call.turns.resent.Store(1)
	call.turns.settled.Store(3)

	assert.Equal(t, "Inventory turns: 4 granted, 9 deferred, 1 sent again; 3 of 4 machines' last answer stored",
		call.turnTally(4))
}
