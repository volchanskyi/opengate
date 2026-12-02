package main

import (
	"fmt"
	"io"
	"sync/atomic"
	"time"

	"github.com/volchanskyi/opengate/server/internal/protocol"
)

// turnTally counts the inventory turns the fleet's machines took.
type turnTally struct {
	granted, deferred, resent atomic.Int64
	// settled is how many machines the server told their list for the newest call was stored.
	settled atomic.Int64
}

// turnTally is the fleet's turns in one line, the newest call's stored answers read out of
// machines.
func (c *inventoryCall) turnTally(machines int64) string {
	return fmt.Sprintf("Inventory turns: %d granted, %d deferred, %d sent again; %d of %d machines' last answer stored",
		c.turns.granted.Load(), c.turns.deferred.Load(), c.turns.resent.Load(), c.turns.settled.Load(), machines)
}

// current is the newest call's epoch.
func (c *inventoryCall) current() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.epoch
}

// inventoryTurn is one held machine's inventory taken in turn as the agent takes it: asked for
// when a call is due, sent on the grant, asked again after a deferral or a send-again.
type inventoryTurn struct {
	call *inventoryCall
	// answered is the call the server stored; sending is the call asked for or sent, 0 for none.
	answered, sending int
	payload           []byte
	asking            bool
	askAt             time.Time
}

// due reports whether the machine asks for a turn at now: a call it has not had stored is out,
// and no request is out, deferred past now, or answered by a list still unanswered.
func (t *inventoryTurn) due(now time.Time) bool {
	if t.asking || now.Before(t.askAt) {
		return false
	}
	if t.sending == 0 {
		payload, epoch := t.call.due(t.answered)
		if payload == nil {
			return false
		}
		t.payload, t.sending = payload, epoch
	} else if t.askAt.IsZero() {
		return false
	}
	t.asking, t.askAt = true, time.Time{}
	return true
}

// granted is the list the grant sends, or nil when no request is out.
func (t *inventoryTurn) granted() []byte {
	if !t.asking {
		return nil
	}
	t.asking = false
	t.call.turns.granted.Add(1)
	return t.payload
}

// deferred schedules the next request retryAfterSecs from now.
func (t *inventoryTurn) deferred(retryAfterSecs uint32, now time.Time) {
	t.asking = false
	t.askAt = now.Add(time.Duration(retryAfterSecs) * time.Second)
	t.call.turns.deferred.Add(1)
}

// until is how long until a deferred request goes, or 0 with none deferred.
func (t *inventoryTurn) until(now time.Time) time.Duration {
	if t.askAt.IsZero() || !now.Before(t.askAt) {
		return 0
	}
	return t.askAt.Sub(now)
}

// stored settles the sent list's call.
func (t *inventoryTurn) stored() {
	if t.sending == 0 {
		return
	}
	if t.sending == t.call.current() {
		t.call.turns.settled.Add(1)
	}
	t.answered, t.sending, t.payload = t.sending, 0, nil
}

// sendAgain drops the sent list's answer, so the call is due again.
func (t *inventoryTurn) sendAgain() {
	if t.sending == 0 {
		return
	}
	t.call.turns.resent.Add(1)
	t.sending, t.payload, t.asking, t.askAt = 0, nil, false, time.Time{}
}

// askForInventoryTurn writes the machine's request for an inventory turn.
func askForInventoryTurn(codec *protocol.Codec, w io.Writer) error {
	payload, err := codec.EncodeControl(&protocol.ControlMessage{Type: protocol.MsgRequestDiscoverySlot})
	if err != nil {
		return fmt.Errorf("encode inventory turn request: %w", err)
	}
	if err := codec.WriteFrame(w, protocol.FrameControl, payload); err != nil {
		return fmt.Errorf("%w: %w", ErrHeldPeerGone, err)
	}
	return nil
}

// answerTurn serves the server's answers to the machine's inventory turn, and reports whether msg
// was one: a grant sends the list, and the rest move the turn on.
func answerTurn(codec *protocol.Codec, w io.Writer, turn *inventoryTurn, msg *protocol.ControlMessage) (bool, error) {
	switch msg.Type {
	case protocol.MsgGrantDiscovery:
		if payload := turn.granted(); payload != nil {
			if err := codec.WriteFrame(w, protocol.FrameControl, payload); err != nil {
				return true, fmt.Errorf("%w: %w", ErrHeldPeerGone, err)
			}
			turn.call.noteSent()
		}
	case protocol.MsgDeferDiscovery:
		turn.deferred(msg.RetryAfterSecs, time.Now())
	case protocol.MsgDiscoveryStored:
		turn.stored()
	case protocol.MsgResendDiscovery:
		turn.sendAgain()
	default:
		return false, nil
	}
	return true, nil
}
