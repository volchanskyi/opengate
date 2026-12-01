package agentapi

import (
	"context"
	"time"

	"github.com/volchanskyi/opengate/server/internal/dbtx"
	"github.com/volchanskyi/opengate/server/internal/inventory"
	"github.com/volchanskyi/opengate/server/internal/protocol"
)

const (
	// maxDiscoveryPayloadBytes bounds a DiscoveryReport; a full package inventory is far larger
	// than a numeric-telemetry message.
	maxDiscoveryPayloadBytes = 1 << 20
	// minDiscoveryIntervalSeconds throttles reports from a connection that takes no turns; the
	// agent only reports on a profile change.
	minDiscoveryIntervalSeconds = 30
	// discoveryPersistTimeout bounds one inventory's store, which writes a whole list.
	discoveryPersistTimeout = 30 * time.Second
)

// handleRequestDiscoverySlot grants a machine taking turns a place to send its inventory, or tells
// it how long to wait before asking again.
func (a *AgentConn) handleRequestDiscoverySlot() {
	if !a.takesDiscoveryTurns() {
		return
	}
	granted, wait := a.discovery.ask(a)
	answer := &protocol.ControlMessage{Type: protocol.MsgGrantDiscovery}
	if !granted {
		answer = &protocol.ControlMessage{Type: protocol.MsgDeferDiscovery, RetryAfterSecs: wait}
	}
	if err := a.sendControl(answer); err != nil {
		a.discovery.release(a)
		a.logger.Debug("inventory turn not answered", "device_id", a.DeviceID, "error", err)
	}
}

// handleDiscoveryReport stores a report as the device's inventory under the connection's tenant;
// a machine taking turns sends in its turn, frees its place, and hears whether it was stored.
func (a *AgentConn) handleDiscoveryReport(ctx context.Context, msg *protocol.ControlMessage, payloadLen int) error {
	if a.inventory == nil {
		return nil
	}
	turns := a.takesDiscoveryTurns()
	if turns && !a.discovery.use(a) {
		a.dropTelemetry("discovery_without_turn")
		a.answerDiscovery(protocol.MsgResendDiscovery)
		return nil
	}
	if !a.acceptDiscovery(msg.TS, payloadLen, turns) {
		a.discovery.release(a)
		return nil
	}
	components := discoveryComponents(msg)
	if len(components) == 0 {
		a.dropTelemetry("empty_discovery", "type", protocol.MsgDiscoveryReport)
		a.discovery.release(a)
		return nil
	}
	ts := a.telemetryTimestamp(msg.TS)
	started := a.persistWithin(ctx, 1, discoveryPersistTimeout, func(jobCtx context.Context, _ dbtx.Tenant) error {
		err := a.inventory.Replace(jobCtx, a.DeviceID, ts, components)
		if turns {
			a.finishDiscoveryTurn(err == nil)
		}
		if err != nil {
			return err
		}
		if a.metrics != nil {
			a.metrics.InventoryReportsStoredTotal.Inc()
		}
		return nil
	})
	if !started && turns {
		a.finishDiscoveryTurn(false)
	}
	return nil
}

// takesDiscoveryTurns reports whether the machine asks for a turn before each inventory.
func (a *AgentConn) takesDiscoveryTurns() bool {
	return a.discovery != nil && a.requireCapability(protocol.CapDiscoveryTurns) == nil
}

// finishDiscoveryTurn gives the machine's place back and tells it whether its list was stored.
func (a *AgentConn) finishDiscoveryTurn(stored bool) {
	a.discovery.release(a)
	answer := protocol.MsgResendDiscovery
	if stored {
		answer = protocol.MsgDiscoveryStored
	}
	a.answerDiscovery(answer)
}

// answerDiscovery sends the machine one inventory answer. A send that fails is dropped: the
// machine sends its list again at its next check.
func (a *AgentConn) answerDiscovery(answer protocol.ControlMessageType) {
	if err := a.sendControl(&protocol.ControlMessage{Type: answer}); err != nil {
		a.logger.Debug("inventory answer not sent", "device_id", a.DeviceID, "answer", answer, "error", err)
	}
}

// askForMissingInventory asks a machine taking turns for its list when the server holds none for
// its device, so a list lost before it was stored is sent again at the next sign-in.
func (a *AgentConn) askForMissingInventory(ctx context.Context) {
	if a.inventory == nil || a.requireCapability(protocol.CapDiscoveryTurns) != nil {
		return
	}
	held, err := a.inventory.ListForDevice(ctx, a.DeviceID, 1)
	if err != nil {
		a.logger.Warn("read inventory at sign-in", "device_id", a.DeviceID, "error", err)
		return
	}
	if len(held) == 0 {
		a.answerDiscovery(protocol.MsgResendDiscovery)
	}
}

// acceptDiscovery enforces the discovery payload cap, and the interval floor on a connection that
// takes no turns; the line meters one that does.
func (a *AgentConn) acceptDiscovery(ts int64, payloadLen int, turns bool) bool {
	if payloadLen > maxDiscoveryPayloadBytes {
		a.dropTelemetry("discovery_payload_too_large", "bytes", payloadLen)
		return false
	}
	if ts > 0 && !turns {
		if a.telemetryLast == nil {
			a.telemetryLast = make(map[telemetryFloor]int64)
		}
		discovery := telemetryFloor{msgType: protocol.MsgDiscoveryReport}
		if last, ok := a.telemetryLast[discovery]; ok && ts-last < minDiscoveryIntervalSeconds {
			a.dropTelemetry("discovery_interval_floor", "ts", ts, "last_ts", last)
			return false
		}
		a.telemetryLast[discovery] = ts
	}
	return a.acceptedTelemetry(protocol.MsgDiscoveryReport)
}

// discoveryComponents flattens the DiscoveryReport categories into inventory components, naming
// each by its owning process, unit, engine, container or package.
func discoveryComponents(msg *protocol.ControlMessage) []inventory.Component {
	out := make([]inventory.Component, 0,
		len(msg.Ports)+len(msg.Services)+len(msg.DBEngines)+len(msg.Containers)+len(msg.Packages))
	for _, p := range msg.Ports {
		out = append(out, inventory.Component{Kind: inventory.KindPort, Name: p.Process, Proto: p.Proto, Port: p.Port})
	}
	for _, s := range msg.Services {
		out = append(out, inventory.Component{Kind: inventory.KindService, Name: s.Name, State: s.State})
	}
	for _, e := range msg.DBEngines {
		out = append(out, inventory.Component{Kind: inventory.KindDBEngine, Name: e.Engine, Version: e.Version, Port: e.Port})
	}
	for _, c := range msg.Containers {
		out = append(out, inventory.Component{Kind: inventory.KindContainer, Name: c.Name, Runtime: c.Runtime, Image: c.Image, State: c.State})
	}
	for _, pk := range msg.Packages {
		out = append(out, inventory.Component{Kind: inventory.KindPackage, Name: pk.Name, Version: pk.Version})
	}
	return out
}
