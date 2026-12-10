package agentapi

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/volchanskyi/opengate/server/internal/cert"
	"github.com/volchanskyi/opengate/server/internal/certledger"
	"github.com/volchanskyi/opengate/server/internal/device"
	"github.com/volchanskyi/opengate/server/internal/devicecert"
	"github.com/volchanskyi/opengate/server/internal/inventory"
	appmetrics "github.com/volchanskyi/opengate/server/internal/metrics"
	"github.com/volchanskyi/opengate/server/internal/notifications"
	"github.com/volchanskyi/opengate/server/internal/protocol"
	"github.com/volchanskyi/opengate/server/internal/relay"
	"github.com/volchanskyi/opengate/server/internal/rules"
	"github.com/volchanskyi/opengate/server/internal/settings"
	"github.com/volchanskyi/opengate/server/internal/stunhelper"
	"github.com/volchanskyi/opengate/server/internal/telemetry"
	"github.com/volchanskyi/opengate/server/internal/updater"
)

// AgentServer accepts QUIC connections from agents and manages their lifecycle.
type AgentServer struct {
	cert          *cert.Manager
	devices       device.Repository
	hardware      device.HardwareRepository
	deviceUpdates updater.DeviceUpdateRepository
	telemetry     ReadingWriter
	inventory     inventory.Repository
	relay         *relay.Relay
	notifier      notifications.Notifier
	scheduler     *BackfillScheduler
	alertRules    AlertRuleProvider
	customers     CustomerDirectory
	alertStore    AlertRecorder
	ruleCatalog   *rules.Catalogue
	coverage      *RuleCoverageStore
	ruleCoverage  UnsupportedCoverageStore
	fleetCoverage InstallCounter
	settings      settings.Reader
	metrics       *appmetrics.Metrics
	helper        *stunhelper.Helper
	quicHost      string   // extra DNS SAN for the server certificate
	conns         sync.Map // map[protocol.DeviceID]*AgentConn
	statusGate    deviceStatusGate
	count         atomic.Int64
	tombstones    sync.Map // map[protocol.DeviceID]struct{} — deleted devices (in-memory deny-list)
	// seenTenants holds every tenant a machine has connected in since start-up, so the presence
	// sweep reconciles a tenant whose last machine left while its offline write failed.
	seenTenants sync.Map // map[uuid.UUID]struct{}
	// resend remembers the last store restart, which a machine offline then is told at connect.
	resend resendState
	// allowance bounds what every connection together holds read and not yet handled.
	allowance *readAllowance
	// receive bounds how far every connection together grows its transport window past the opening one.
	receive *receiveBudget
	// discovery lets a few connections at a time send an inventory.
	discovery *discoveryLine
	// line meters sign-ins to the processor; customerNote seats each machine in its customer's turn.
	line           *signInLine
	customerNote   customerNote
	tombstoneStore tombstoneLoader
	// issuer records and renews machine certificates; admission reads its ledger.
	issuer   *devicecert.Issuer
	renewals *renewals
	// restricted holds the connections admitted only to renew, which s.conns never holds.
	restricted sync.Map // map[*AgentConn]struct{}
	refusals   hourlyLog
	// sharedIdentityLog logs a second live machine on one identity once an hour per device.
	sharedIdentityLog hourlyLog
	logger            *slog.Logger
	addrCh            chan string // signals the actual listen address
	addrOnce          sync.Once
}

// AgentServerConfig gathers the AgentServer constructor's dependencies.
type AgentServerConfig struct {
	Cert          *cert.Manager
	Devices       device.Repository
	Hardware      device.HardwareRepository
	DeviceUpdates updater.DeviceUpdateRepository
	// Telemetry takes every reading machines send; optional, nil drops them uncounted.
	Telemetry ReadingWriter
	Inventory inventory.Repository
	Relay     *relay.Relay
	Notifier  notifications.Notifier
	Metrics   *appmetrics.Metrics
	// Helper answers address requests on the QUIC port; nil leaves non-QUIC packets unread.
	Helper   *stunhelper.Helper
	QuicHost string
	Logger   *slog.Logger
	// AlertRules provides each agent's threshold-alert ruleset for its place in the
	// tenancy ladder. Optional; nil falls back to DefaultAlertRules for every tenant.
	AlertRules AlertRuleProvider
	// Customers lists a tenant's customers, whose held rule settings a tenant-wide change reads
	// again. Optional.
	Customers CustomerDirectory
	// ProcessorShare is the processors the server's container allows, which sizes the sign-in
	// line; zero is every processor of the machine.
	ProcessorShare float64
	// RuleCoverage persists which machines cannot evaluate a rule at all.
	// Optional; nil keeps coverage in memory.
	RuleCoverage UnsupportedCoverageStore
	// FleetCoverage counts the fleet size and, per rule, the machines that cannot evaluate it.
	// Optional; nil leaves fleet-wide coverage unreported.
	FleetCoverage InstallCounter
	// Settings reads a machine's place in the tenancy ladder so alerts and vitals carry
	// the right customer. Optional; nil leaves each connection with the rungs it knows.
	Settings settings.Reader
	// Tombstones is the persisted deny-list that warms the in-memory cache at startup.
	// Optional; nil disables warming, and live purges still update the cache.
	Tombstones tombstoneLoader
	// AlertStore files alerts from connected agents. Optional; nil counts every alert
	// as a typed drop, so an unstored alert never reads as a stored one.
	AlertStore AlertRecorder
	// RuleCatalogue lists the rules this build ships; an alert naming another is refused.
	// Optional; nil accepts any rule id.
	RuleCatalogue *rules.Catalogue
	// Issuer records and renews machine certificates. Without one every machine is refused, since
	// admission reads the certificate ledger.
	Issuer *devicecert.Issuer
}

// catchUpFill reads the writer's catch-up queue, or reports it empty when no writer is wired.
func catchUpFill(writer ReadingWriter) func() float64 {
	if writer == nil {
		return nil
	}
	return func() float64 { return writer.Fill(telemetry.ClassCatchUp) }
}

// NewAgentServer creates a new AgentServer.
func NewAgentServer(cfg AgentServerConfig) *AgentServer {
	s := &AgentServer{
		cert:           cfg.Cert,
		devices:        cfg.Devices,
		hardware:       cfg.Hardware,
		deviceUpdates:  cfg.DeviceUpdates,
		telemetry:      cfg.Telemetry,
		inventory:      cfg.Inventory,
		discovery:      newDiscoveryLine(discoveryStoresAtOnce),
		relay:          cfg.Relay,
		notifier:       cfg.Notifier,
		scheduler:      NewBackfillScheduler(DefaultBackfillSchedulerConfig(), nil, nil, catchUpFill(cfg.Telemetry)),
		alertRules:     resolveAlertRuleProvider(cfg.AlertRules),
		customers:      cfg.Customers,
		alertStore:     cfg.AlertStore,
		ruleCatalog:    cfg.RuleCatalogue,
		coverage:       NewRuleCoverageStore(),
		ruleCoverage:   cfg.RuleCoverage,
		fleetCoverage:  cfg.FleetCoverage,
		settings:       cfg.Settings,
		metrics:        cfg.Metrics,
		helper:         cfg.Helper,
		quicHost:       cfg.QuicHost,
		tombstoneStore: cfg.Tombstones,
		issuer:         cfg.Issuer,
		logger:         cfg.Logger,
		addrCh:         make(chan string, 1),
		allowance:      newReadAllowance(readAllowanceFor(debug.SetMemoryLimit(-1))),
		receive:        newReceiveBudget(receiveBudgetFor(debug.SetMemoryLimit(-1))),
		line:           newSignInLineFor(cfg.ProcessorShare, cfg.Metrics),
	}
	if cfg.Issuer != nil {
		s.renewals = &renewals{
			cert:            cfg.Cert,
			issuer:          cfg.Issuer,
			devices:         cfg.Devices,
			deleted:         s.isTombstoned,
			closeSuperseded: s.closeSuperseded,
		}
	}
	return s
}

// isTombstoned reports whether a device is on the in-memory deny-list.
func (s *AgentServer) isTombstoned(id protocol.DeviceID) bool {
	_, ok := s.tombstones.Load(id)
	return ok
}

// Erased reports whether a device is on the deny-list, which the numeric writer reads just
// before each request so nothing reaches the store for a machine after its erasure.
func (s *AgentServer) Erased(id protocol.DeviceID) bool { return s.isTombstoned(id) }

// closeSuperseded closes every live connection presenting one of the given certificates.
func (s *AgentServer) closeSuperseded(prints []certledger.Fingerprint) {
	doomed := make(map[certledger.Fingerprint]struct{}, len(prints))
	for _, fp := range prints {
		doomed[fp] = struct{}{}
	}
	s.eachLiveConn(func(ac *AgentConn) {
		if _, hit := doomed[ac.certFP]; hit && ac.quicConn != nil {
			s.logger.Info("closing a connection on a superseded certificate", "device_id", ac.DeviceID)
			closeWithCode(ac.quicConn, protocol.CloseCertificateRefused, "superseded")
		}
	})
}

// eachLiveConn visits every admitted connection, restricted ones included.
func (s *AgentServer) eachLiveConn(visit func(*AgentConn)) {
	s.conns.Range(func(_, v any) bool {
		visit(v.(*AgentConn))
		return true
	})
	s.restricted.Range(func(k, _ any) bool {
		visit(k.(*AgentConn))
		return true
	})
}

// ConnectedAgentCount returns the number of currently connected agents.
func (s *AgentServer) ConnectedAgentCount() int {
	return int(s.count.Load())
}

// GetAgent returns the AgentConn for the given device, or nil if not connected.
func (s *AgentServer) GetAgent(deviceID protocol.DeviceID) *AgentConn {
	val, ok := s.conns.Load(deviceID)
	if !ok {
		return nil
	}
	return val.(*AgentConn)
}

// ListConnectedAgents returns all currently connected agents.
func (s *AgentServer) ListConnectedAgents() []*AgentConn {
	var agents []*AgentConn
	s.conns.Range(func(_, value any) bool {
		agents = append(agents, value.(*AgentConn))
		return true
	})
	return agents
}

// addrWait bounds how long Addr waits for the listener to bind: wide enough for a slow
// machine, short enough that a listener that never comes up is reported.
const addrWait = 30 * time.Second

// Addr waits for the listener and returns its address, or the empty string when it never
// bound, so a dial fails immediately and never waits on a channel nobody writes.
func (s *AgentServer) Addr() string {
	addr, listening := waitForAddr(s.addrCh, addrWait)
	if !listening {
		s.logger.Error("the agent listener did not bind", "waited", addrWait)
	}
	return addr
}

// waitForAddr reads the address the listener published, and reports whether one
// arrived before the wait ran out.
func waitForAddr(ch <-chan string, wait time.Duration) (string, bool) {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case addr := <-ch:
		return addr, true
	case <-timer.C:
		return "", false
	}
}

// ListenAndServe opens the machine port at addr and serves it until ctx is cancelled.
func (s *AgentServer) ListenAndServe(ctx context.Context, addr string) error {
	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return fmt.Errorf("resolve addr: %w", err)
	}
	udpConn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return fmt.Errorf("listen udp: %w", err)
	}
	// quic-go leaves a port it was handed open, so the opener closes it.
	defer func() { _ = udpConn.Close() }()
	return s.serve(ctx, udpConn)
}

// serve takes machines in over port until ctx is cancelled, and fails once port does.
func (s *AgentServer) serve(ctx context.Context, port net.PacketConn) error {
	var extraDNS []string
	if s.quicHost != "" {
		extraDNS = append(extraDNS, s.quicHost)
	}
	tlsCfg, err := s.cert.ServerTLSConfig(extraDNS...)
	if err != nil {
		return fmt.Errorf("server TLS config: %w", err)
	}

	quicCfg := machineQUICConfig(s.receive)

	tr := &quic.Transport{Conn: port, ConnContext: s.refuseWhileLineFull}
	defer tr.Close()

	listener, err := tr.Listen(tlsCfg, quicCfg)
	if err != nil {
		return fmt.Errorf("quic listen: %w", err)
	}
	defer listener.Close()

	// The helper shares the port: quic-go hands it packets without the QUIC fixed bit, and
	// its queue drops overflow without holding up a machine's packets.
	if s.helper != nil {
		go func() {
			if err := s.helper.Serve(ctx, tr, s.observeHelperRequest); err != nil {
				s.logger.Error("helper stopped", "error", err)
			}
		}()
	}

	actualAddr := listener.Addr().String()
	s.addrOnce.Do(func() {
		s.addrCh <- actualAddr
		close(s.addrCh)
	})

	s.logger.Info("agent QUIC server listening", "addr", actualAddr)

	errs := make([]error, machineTakersWaiting)
	var takers sync.WaitGroup
	for i := range errs {
		takers.Go(func() { errs[i] = s.takeMachines(ctx, listener) })
	}
	takers.Wait()
	for _, err := range errs {
		if err != nil {
			return fmt.Errorf("take machines: %w", err)
		}
	}
	return nil
}

// machineTakersWaiting is how many tasks wait in Accept: quic-go hands a finished connection to a
// waiting task before using its 32 places, so 96 are taken in while every task is held back.
const machineTakersWaiting = 64

// takeMachines hands each connected machine to a goroutine of its own until ctx ends; quic-go's
// Accept fails otherwise only once the listener has closed, so any other error ends it.
func (s *AgentServer) takeMachines(ctx context.Context, listener *quic.Listener) error {
	for {
		conn, err := listener.Accept(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}

		s.receive.watch(conn)
		go s.accept(ctx, conn)
	}
}

// observeHelperRequest counts one packet the helper read, by what it did with it.
func (s *AgentServer) observeHelperRequest(result string) {
	if s.metrics != nil {
		s.metrics.ObserveHelperRequest(result)
	}
}
