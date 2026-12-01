package agentapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/volchanskyi/opengate/server/internal/dbtx"
	"github.com/volchanskyi/opengate/server/internal/device"
	appmetrics "github.com/volchanskyi/opengate/server/internal/metrics"
	"github.com/volchanskyi/opengate/server/internal/notifications"
	"github.com/volchanskyi/opengate/server/internal/protocol"
)

// accept handles a single QUIC connection: the handshake, then admission, which removes a deleted
// machine, refuses a certificate the ledger does not vouch for, and restricts an expired one.
func (s *AgentServer) accept(ctx context.Context, conn *quic.Conn) {
	logger := s.logger.With("remote_addr", conn.RemoteAddr())

	stream, err := s.acceptControlStream(ctx, conn, logger)
	if err != nil {
		return
	}

	result, err := s.performHandshake(ctx, conn, stream, logger)
	if err != nil {
		return
	}

	logger = logger.With("device_id", result.DeviceID)
	logger.Info("handshake complete", "fast_path", result.Skipped)

	if s.isTombstoned(result.DeviceID) {
		s.deliverRemovalOrder(stream, conn, logger)
		return
	}

	verdict := s.admit(conn.ConnectionState().TLS.PeerCertificates)
	if verdict.refusal != "" {
		s.refuse(conn, verdict, logger)
		return
	}
	if superseded := s.issuer.Ledger().MarkSeen(verdict.fp, s.cert.Now()); len(superseded) > 0 {
		s.closeSuperseded(superseded)
	}
	if verdict.restricted() {
		s.serveRestricted(ctx, stream, conn, verdict, logger)
		return
	}

	deviceID := result.DeviceID
	ac := &AgentConn{
		DeviceID:      deviceID,
		isTombstoned:  func() bool { return s.isTombstoned(deviceID) },
		stream:        stream,
		codec:         &protocol.Codec{},
		devices:       s.devices,
		hardware:      s.hardware,
		deviceUpdates: s.deviceUpdates,
		telemetry:     s.telemetry,
		inventory:     s.inventory,
		discovery:     s.discovery,
		scheduler:     s.scheduler,
		alertRules:    s.alertRules,
		alertStore:    s.alertStore,
		ruleCatalog:   s.ruleCatalog,
		coverage:      s.coverage,
		ruleCoverage:  s.ruleCoverage,
		settings:      s.settings,
		metrics:       s.metrics,
		logger:        logger,
		quicConn:      conn,
		certFP:        verdict.fp,
		leaf:          verdict.class.Leaf,
		authority:     verdict.class.Authority,
		renewal:       s.renewals,
		trustBundle:   s.cert.CACertPEM(),
		pongs:         make(chan struct{}, 1),
		registered:    s.resendOnConnect,
		allowance:     s.allowance,
	}

	// A machine never seen signs in to the default tenant, and one seen before to its own.
	ctx = dbtx.WithDefaultTenant(ctx, false)
	msg, signedIn, leaveLine, err := s.signIn(ctx, ac)
	if errors.Is(err, errComeBackLater) {
		s.tellToComeBackLater(ctx, ac, stream, conn, logger)
		return
	}
	if err != nil {
		logger.Warn("sign-in refused; the machine dials again", "error", err)
		_ = stream.Close()
		closeWithCode(conn, protocol.CloseBye, "bye")
		return
	}
	ctx = dbtx.WithTenant(ctx, signedIn.TenantID, false)
	s.announceOnline(ctx, ac, msg.Hostname)
	defer s.unregisterConn(stream, conn, ac, msg.Hostname, logger)
	ac.afterSignIn(ctx, msg, signedIn)
	leaveLine()
	s.runControlLoop(ctx, ac, logger)
}

// hold puts the connection in the server map and returns the one it replaced, or nil. The newest
// connection for a device wins once its sign-in commits.
func (s *AgentServer) hold(ac *AgentConn) *AgentConn {
	older, replaced := s.conns.Swap(ac.DeviceID, ac)
	if !replaced {
		s.count.Add(1)
		return nil
	}
	return older.(*AgentConn)
}

// retireReplaced probes the connection a committed sign-in replaced, then closes it with code 6.
func (s *AgentServer) retireReplaced(ctx context.Context, older, newer *AgentConn) {
	if older != nil {
		go s.retire(context.WithoutCancel(ctx), older, newer)
	}
}

// letGo gives the machine back the connection ac replaced, or holds none, once ac's sign-in has
// failed to commit.
func (s *AgentServer) letGo(ac, older *AgentConn) {
	if older != nil {
		s.conns.CompareAndSwap(ac.DeviceID, ac, older)
		return
	}
	if s.conns.CompareAndDelete(ac.DeviceID, ac) {
		s.count.Add(-1)
	}
}

// announceOnline records the connection's tenant for the presence sweep and emits the online event.
func (s *AgentServer) announceOnline(ctx context.Context, ac *AgentConn, hostname string) {
	s.seenTenants.Store(presenceTenant(ac), struct{}{})
	onlineEvt := notifications.Event{
		Type:           notifications.EventDeviceOnline,
		DeviceID:       ac.DeviceID,
		DeviceHostname: hostname,
		Timestamp:      time.Now(),
	}
	_ = s.notifier.Notify(ctx, onlineEvt)
}

// livenessProbeWait is how long a replaced connection has to answer a ping before it counts as
// already dead.
const livenessProbeWait = 2 * time.Second

// retire closes a replaced connection with code 6. One that still answers a ping is a second live
// machine presenting the same identity, which is logged and recorded on the device.
func (s *AgentServer) retire(ctx context.Context, older, newer *AgentConn) {
	live := older.answersPing(livenessProbeWait)
	if older.quicConn != nil {
		closeWithCode(older.quicConn, protocol.CloseReplacedByNewerConnection, "replaced by a newer connection")
	}
	if !live {
		return
	}
	addresses := []string{remoteHost(older), remoteHost(newer)}
	if s.sharedIdentityLog.due(older.DeviceID.String(), time.Now()) {
		s.logger.Warn("identity in use on two machines",
			"device_id", older.DeviceID, "addresses", addresses)
	}
	if err := s.devices.RecordSharedIdentity(ctx, older.DeviceID, addresses, time.Now()); err != nil {
		s.logger.Warn("record shared identity", "device_id", older.DeviceID, "error", err)
	}
}

// remoteHost is the address a connection arrived from, without its port.
func remoteHost(ac *AgentConn) string {
	if ac.quicConn == nil {
		return ""
	}
	addr := ac.quicConn.RemoteAddr().String()
	if host, _, err := net.SplitHostPort(addr); err == nil {
		return host
	}
	return addr
}

// unregisterConn releases the device's status and closes the stream and
// connection.
func (s *AgentServer) unregisterConn(stream *quic.Stream, conn *quic.Conn, ac *AgentConn, hostname string, logger *slog.Logger) {
	// Runs first so handlers still holding this connection stop writing for the machine.
	ac.markReleased()
	s.releaseDeviceStatus(ac, hostname, logger)
	_ = stream.Close()
	closeWithCode(conn, protocol.CloseBye, "bye")
	logger.Info("agent disconnected")
}

// releaseDeviceStatus marks the device offline when this connection is still the one held for it.
// The map check and the status write share the device's gate so a reconnect is never overwritten.
func (s *AgentServer) releaseDeviceStatus(ac *AgentConn, hostname string, logger *slog.Logger) {
	defer s.statusGate.enter(ac.DeviceID)()

	if !s.conns.CompareAndDelete(ac.DeviceID, ac) {
		logger.Info("skipping offline transition, newer connection exists")
		return
	}
	// The grant and the rule coverage belong to the machine, so only its current connection's
	// departure drops them.
	s.scheduler.Release(ac.DeviceID)
	s.coverage.Forget(ac.DeviceID)
	s.count.Add(-1)
	offlineCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	offlineCtx = dbtx.WithTenant(offlineCtx, presenceTenant(ac), false)
	// The presence sweep takes the row offline when this write fails.
	if err := s.devices.SetStatus(offlineCtx, ac.DeviceID, device.StatusOffline); err != nil {
		logger.Error("set device offline", "error", err)
		if s.metrics != nil {
			s.metrics.ObservePresenceWriteFailure(appmetrics.PresenceAtDisconnect)
		}
	}
	offlineEvt := notifications.Event{
		Type:           notifications.EventDeviceOffline,
		DeviceID:       ac.DeviceID,
		DeviceHostname: hostname,
		Timestamp:      time.Now(),
	}
	_ = s.notifier.Notify(offlineCtx, offlineEvt)
}

// deviceStatusGate serializes one device's status transitions.
// A lock exists only while a transition is in flight, and the zero value is ready to use.
type deviceStatusGate struct {
	mu    sync.Mutex
	locks map[protocol.DeviceID]*deviceStatusLock
}

type deviceStatusLock struct {
	mu      sync.Mutex
	waiting int
}

// enter blocks until the device's gate is free and returns the function that leaves it.
func (g *deviceStatusGate) enter(id protocol.DeviceID) func() {
	g.mu.Lock()
	if g.locks == nil {
		g.locks = make(map[protocol.DeviceID]*deviceStatusLock)
	}
	lock, ok := g.locks[id]
	if !ok {
		lock = &deviceStatusLock{}
		g.locks[id] = lock
	}
	lock.waiting++
	g.mu.Unlock()

	lock.mu.Lock()
	return func() {
		lock.mu.Unlock()
		g.mu.Lock()
		defer g.mu.Unlock()
		lock.waiting--
		if lock.waiting == 0 {
			delete(g.locks, id)
		}
	}
}

// inFlight names the devices currently holding a gate.
func (g *deviceStatusGate) inFlight() []protocol.DeviceID {
	g.mu.Lock()
	defer g.mu.Unlock()
	ids := make([]protocol.DeviceID, 0, len(g.locks))
	for id := range g.locks {
		ids = append(ids, id)
	}
	return ids
}

// runControlLoop processes control messages until the stream errors or the context is cancelled.
func (s *AgentServer) runControlLoop(ctx context.Context, ac *AgentConn, logger *slog.Logger) {
	for {
		if err := ac.handleControl(ctx); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || ctx.Err() != nil {
				return
			}
			logger.Error("control loop error", "error", err)
			return
		}
	}
}

// acceptControlStream accepts the agent-opened control stream and closes the connection on error.
func (s *AgentServer) acceptControlStream(ctx context.Context, conn *quic.Conn, logger *slog.Logger) (*quic.Stream, error) {
	acceptCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	stream, err := conn.AcceptStream(acceptCtx)
	if err != nil {
		logger.Error("accept control stream", "error", err)
		closeWithCode(conn, protocol.CloseStreamAcceptFailed, "stream accept failed")
		return nil, err
	}
	return stream, nil
}

// performHandshake performs the agent handshake on the given stream. On failure
// it closes the connection.
func (s *AgentServer) performHandshake(ctx context.Context, conn *quic.Conn, stream *quic.Stream, logger *slog.Logger) (*HandshakeResult, error) {
	tlsState := conn.ConnectionState().TLS
	// Counted before the application handshake so the series covers every TLS handshake.
	if s.metrics != nil {
		s.metrics.ObserveAgentTLSHandshake(tlsState.DidResume)
	}
	peerCerts := make([][]byte, len(tlsState.PeerCertificates))
	for i, c := range tlsState.PeerCertificates {
		peerCerts[i] = c.Raw
	}

	handshaker := NewHandshaker(s.cert)
	hsCtx, hsCancel := context.WithTimeout(ctx, 10*time.Second)
	defer hsCancel()
	result, err := handshaker.PerformHandshake(hsCtx, stream, peerCerts)
	if err != nil {
		logger.Error("handshake failed", "error", err)
		closeWithCode(conn, protocol.CloseHandshakeRefused, "handshake failed")
		return nil, err
	}
	return result, nil
}
