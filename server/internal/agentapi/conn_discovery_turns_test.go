package agentapi

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/volchanskyi/opengate/server/internal/db"
	"github.com/volchanskyi/opengate/server/internal/dbtx"
	"github.com/volchanskyi/opengate/server/internal/inventory"
	"github.com/volchanskyi/opengate/server/internal/protocol"
	"github.com/volchanskyi/opengate/server/internal/testutil"
)

// withTurns is what a machine that asks for inventory turns advertises.
var withTurns = []protocol.AgentCapability{protocol.CapDiscovery, protocol.CapDiscoveryTurns}

// machineStream feeds the connection what the machine sends and records what it is sent.
type machineStream struct {
	in bytes.Buffer
	sentStream
}

func (s *machineStream) Read(p []byte) (int, error) { return s.in.Read(p) }

// turnsConn is a connection sharing line, its machine advertising caps.
func turnsConn(line *discoveryLine, inv inventory.Repository, caps ...protocol.AgentCapability) (*AgentConn, *machineStream) {
	stream := &machineStream{}
	ac := &AgentConn{
		DeviceID:  uuid.New(),
		TenantID:  uuid.New(),
		stream:    stream,
		codec:     &protocol.Codec{},
		inventory: inv,
		discovery: line,
		logger:    testLogger(),
	}
	ac.setMeta("linux", "amd64", "0.1.0", caps)
	return ac, stream
}

// deliver hands the connection one message from its machine, read and handled as the loop does.
func deliver(t *testing.T, ac *AgentConn, stream *machineStream, msg *protocol.ControlMessage) {
	t.Helper()
	payload, err := ac.codec.EncodeControl(msg)
	require.NoError(t, err)
	require.NoError(t, ac.codec.WriteFrame(&stream.in, protocol.FrameControl, payload))
	require.NoError(t, ac.handleControl(tenantCtx(ac.TenantID)))
}

// askForTurn is a machine's request for an inventory turn.
func askForTurn() *protocol.ControlMessage {
	return &protocol.ControlMessage{Type: protocol.MsgRequestDiscoverySlot}
}

// packageList is a machine's one-package inventory.
func packageList() *protocol.ControlMessage {
	return &protocol.ControlMessage{
		Type: protocol.MsgDiscoveryReport, TS: time.Now().Unix(),
		Packages: []protocol.DiscoveredPackage{{Name: "openssl", Version: "3.0.13"}},
	}
}

// sentAt waits for the nth message the machine is sent and returns it.
func sentAt(t *testing.T, stream *machineStream, n int) *protocol.ControlMessage {
	t.Helper()
	var msgs []*protocol.ControlMessage
	require.Eventually(t, func() bool {
		var err error
		msgs, err = stream.controls()
		return err == nil && len(msgs) >= n
	}, 2*time.Second, time.Millisecond, "the machine was sent fewer than %d messages", n)
	return msgs[n-1]
}

// storedInventory answers every store with err.
func storedInventory(err error) *answeringInventory {
	return &answeringInventory{err: err, answered: make(chan struct{}, 4)}
}

func TestAMachineAskingWhileEveryPlaceIsTakenWaitsOneToThirtySecondsUntilAPlaceFrees(t *testing.T) {
	line := newDiscoveryLine(1)
	inv := storedInventory(nil)
	holder, toHolder := turnsConn(line, inv, withTurns...)
	asker, toAsker := turnsConn(line, inv, withTurns...)

	deliver(t, holder, toHolder, askForTurn())
	assert.Equal(t, protocol.MsgGrantDiscovery, sentAt(t, toHolder, 1).Type)

	deliver(t, asker, toAsker, askForTurn())
	deferred := sentAt(t, toAsker, 1)
	assert.Equal(t, protocol.MsgDeferDiscovery, deferred.Type)
	assert.GreaterOrEqual(t, deferred.RetryAfterSecs, uint32(1))
	assert.LessOrEqual(t, deferred.RetryAfterSecs, uint32(30))

	deliver(t, holder, toHolder, packageList())
	assert.Equal(t, protocol.MsgDiscoveryStored, sentAt(t, toHolder, 2).Type)

	deliver(t, asker, toAsker, askForTurn())
	assert.Equal(t, protocol.MsgGrantDiscovery, sentAt(t, toAsker, 2).Type,
		"the stored list freed its place")
}

func TestAnInventoryTheStoreRefusedIsSentAgainAndFreesItsPlace(t *testing.T) {
	line := newDiscoveryLine(1)
	machine, stream := turnsConn(line, storedInventory(errors.New("database gone")), withTurns...)

	deliver(t, machine, stream, askForTurn())
	deliver(t, machine, stream, packageList())

	assert.Equal(t, protocol.MsgResendDiscovery, sentAt(t, stream, 2).Type)
	require.Eventually(t, func() bool {
		granted, _ := line.ask(&AgentConn{})
		return granted
	}, 2*time.Second, time.Millisecond, "a refused store frees its place")
}

func TestAnInventoryFromAMachineHoldingNoPlaceIsSentAgainUnstored(t *testing.T) {
	inv := storedInventory(nil)
	machine, stream := turnsConn(newDiscoveryLine(1), inv, withTurns...)

	deliver(t, machine, stream, packageList())

	assert.Equal(t, protocol.MsgResendDiscovery, sentAt(t, stream, 1).Type)
	assert.Empty(t, inv.answered, "a list sent without a turn is never stored")
}

func TestAMachineWithTurnsSendsAgainAtOnceAfterAStoreThatFailed(t *testing.T) {
	inv := storedInventory(errors.New("database gone"))
	machine, stream := turnsConn(newDiscoveryLine(1), inv, withTurns...)

	deliver(t, machine, stream, askForTurn())
	deliver(t, machine, stream, packageList())
	require.Equal(t, protocol.MsgResendDiscovery, sentAt(t, stream, 2).Type)
	inv.err = nil
	<-inv.answered

	deliver(t, machine, stream, askForTurn())
	deliver(t, machine, stream, packageList())
	assert.Equal(t, protocol.MsgDiscoveryStored, sentAt(t, stream, 4).Type,
		"the list sent again within seconds is stored, whatever the interval floor")
}

func TestAnInventoryRefusedAStoreSlotIsSentAgainAndFreesItsPlace(t *testing.T) {
	line := newDiscoveryLine(1)
	machine, stream := turnsConn(line, storedInventory(nil), withTurns...)
	machine.telemetrySlots = make(chan struct{}, 1)
	machine.telemetrySlots <- struct{}{}

	deliver(t, machine, stream, askForTurn())
	deliver(t, machine, stream, packageList())

	assert.Equal(t, protocol.MsgResendDiscovery, sentAt(t, stream, 2).Type)
	granted, _ := line.ask(&AgentConn{})
	assert.True(t, granted, "a list refused a slot frees its place")
}

func TestAMachineWithoutTurnsIsStoredAndAnsweredNothing(t *testing.T) {
	inv := storedInventory(nil)
	machine, stream := turnsConn(newDiscoveryLine(1), inv, protocol.CapDiscovery)

	deliver(t, machine, stream, packageList())

	select {
	case <-inv.answered:
	case <-time.After(2 * time.Second):
		t.Fatal("the inventory was never stored")
	}
	assert.Zero(t, stream.sent(), "a machine that does not read answers is sent none")
}

func TestAMachineWithoutTurnsAskingForOneIsAnsweredNothing(t *testing.T) {
	line := newDiscoveryLine(1)
	machine, stream := turnsConn(line, storedInventory(nil), protocol.CapDiscovery)

	deliver(t, machine, stream, askForTurn())

	assert.Zero(t, stream.sent())
	granted, _ := line.ask(&AgentConn{})
	assert.True(t, granted, "a machine without turns takes no place")
}

func TestAConnectionLetGoFreesItsInventoryPlace(t *testing.T) {
	line := newDiscoveryLine(1)
	machine, stream := turnsConn(line, storedInventory(nil), withTurns...)
	deliver(t, machine, stream, askForTurn())

	machine.markReleased()

	granted, _ := line.ask(&AgentConn{})
	assert.True(t, granted)
}

// listedInventory holds rows for every device and stores nothing.
type listedInventory struct{ rows []inventory.Component }

func (r *listedInventory) Replace(context.Context, uuid.UUID, time.Time, []inventory.Component) error {
	return nil
}

func (r *listedInventory) ListForDevice(_ context.Context, _ uuid.UUID, limit int) ([]inventory.Component, error) {
	return r.rows[:min(limit, len(r.rows))], nil
}

// signInWith registers a machine advertising caps over a device store, its inventory holding
// rows, and returns what the machine was sent.
func signInWith(t *testing.T, store *db.PostgresStore, rows []inventory.Component, caps ...protocol.AgentCapability) []*protocol.ControlMessage {
	t.Helper()
	ctx := dbtx.WithDefaultTenant(context.Background(), false)
	site := testutil.SeedSite(t, ctx, store)
	ac := newMetaTestConn(t, store, uuid.New(), site.ID)
	stream := &sentStream{}
	ac.stream = stream
	ac.inventory = &listedInventory{rows: rows}
	msg := registerMsg()
	msg.Capabilities = caps

	require.NoError(t, ac.handleRegister(ctx, msg))
	sent, err := stream.controls()
	require.NoError(t, err)
	return sent
}

func TestAMachineWithTurnsWhoseListTheServerLacksIsAskedForItAtSignIn(t *testing.T) {
	store := testutil.NewTestStore(t)
	held := []inventory.Component{{Kind: inventory.KindPackage, Name: "openssl", Version: "3.0.13"}}

	lacking := signInWith(t, store, nil, withTurns...)
	require.Len(t, lacking, 1)
	assert.Equal(t, protocol.MsgResendDiscovery, lacking[0].Type)

	assert.Empty(t, signInWith(t, store, held, withTurns...), "a list the server holds is not asked for")
	assert.Empty(t, signInWith(t, store, nil, protocol.CapDiscovery),
		"a machine without turns sends its list at start-up unasked")
}
