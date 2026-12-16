// Package acceptance drives the assembled product through a technician's HTTP API and a
// machine's control stream.
package acceptance

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/volchanskyi/opengate/server/internal/amt"
	"github.com/volchanskyi/opengate/server/internal/amt/transport/wsman"
	"github.com/volchanskyi/opengate/server/internal/app"
	"github.com/volchanskyi/opengate/server/internal/dbtx"
	"github.com/volchanskyi/opengate/server/internal/telemetry"
	"github.com/volchanskyi/opengate/server/internal/testutil"
	"github.com/volchanskyi/opengate/server/internal/testvm"
)

// eventually is the budget of every outcome wait; polling replaces sleeping.
const (
	eventually = 10 * time.Second
	poll       = 25 * time.Millisecond
)

// productSecret signs the harness's operator tokens and meets the assembly's minimum length.
const productSecret = "acceptance-harness-secret-32-byte"

// machinesRelayBase is the relay address the product is configured to give machines; nothing
// listens there, so a machine told it was told the setting and no request's address.
const machinesRelayBase = "ws://machines.acceptance.test"

// sessionHelper is the helper both sides of a session are told to ask for their public address.
const sessionHelper = "stun:helper.acceptance.test:9090"

// Product is one whole installation with its own schema, data directory and listeners,
// sharing nothing with other products.
type Product struct {
	t        *testing.T
	assembly *app.Assembly

	// HTTP is the listener a technician uses.
	HTTP *httptest.Server
	// Internal is the cluster-only listener serving metrics and the profiler, which the ingress
	// does not publish.
	Internal *httptest.Server
	// QUICAddr is the address a machine dials.
	QUICAddr string

	// hardware stands in for Intel management hardware, which a test host cannot provide.
	hardware *managedHardware

	// firstCustomerClaimed records whether the installation's own customer has been named.
	firstCustomerClaimed bool

	// readingStore is the numeric store, flushed on demand so written readings are queryable.
	readingStore *telemetry.VMClient

	// clock is the time the product decides certificate questions by, moved by hand.
	clock *productClock

	// observerOnce makes observing, an administrator who sees every customer's machines, on first use.
	observerOnce sync.Once
	observing    *Technician
}

// productClock is the product's certificate clock, which a test moves forward by hand.
type productClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *productClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

// Advance moves the product's certificate clock forward.
func (p *Product) Advance(d time.Duration) {
	p.clock.mu.Lock()
	defer p.clock.mu.Unlock()
	p.clock.t = p.clock.t.Add(d)
}

// productOptions carries a test's choices about which parts of the product to stand up.
type productOptions struct {
	numericTelemetry bool
	sweeps           *app.BackgroundSchedule
	environment      string
}

// ProductOption narrows or widens what newProduct stands up.
type ProductOption func(*productOptions)

// WithNumericTelemetry gives the product a real metrics store, which costs a container.
func WithNumericTelemetry() ProductOption {
	return func(o *productOptions) { o.numericTelemetry = true }
}

// WithEnvironment names the environment the product runs in, which it stamps on every reading.
func WithEnvironment(name string) ProductOption {
	return func(o *productOptions) { o.environment = name }
}

// WithSweeps runs the product's periodic workers on the caller's cadence, which is far
// shorter than the server's minutes-long default.
func WithSweeps(sched app.BackgroundSchedule) ProductOption {
	return func(o *productOptions) { o.sweeps = &sched }
}

// newProduct stands the product up and returns it ready to be spoken to.
func newProduct(t *testing.T, opts ...ProductOption) *Product {
	t.Helper()

	var options productOptions
	for _, opt := range opts {
		opt(&options)
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	hardware := newManagedHardware()
	clock := &productClock{t: time.Now()}

	cfg := app.Config{
		Clock:          clock.Now,
		Store:          testutil.NewTestStore(t),
		DataDir:        t.TempDir(),
		JWTSecret:      productSecret,
		Logger:         logger,
		AMTOperator:    hardware,
		AgentRelayBase: machinesRelayBase,
		Helpers:        sessionHelper,
		Namespace:      options.environment,
	}
	var readingStore *telemetry.VMClient
	if options.numericTelemetry {
		cfg.VictoriaMetricsURL = testvm.BaseURL(t)
		readingStore = telemetry.NewVMClient(cfg.VictoriaMetricsURL, nil)
	}

	ctx, cancel := context.WithCancel(context.Background())
	assembly, err := app.Build(ctx, cfg)
	require.NoError(t, err, "the product must assemble; a missing port fails here, naming itself")

	listening := make(chan struct{})
	go func() {
		defer close(listening)
		_ = assembly.Agents.ListenAndServe(ctx, "127.0.0.1:0")
	}()
	quicAddr := assembly.Agents.Addr()

	if options.sweeps != nil {
		require.NoError(t, assembly.StartBackgroundWorkers(ctx, *options.sweeps),
			"the product's periodic workers must start")
	}

	httpSrv := httptest.NewServer(assembly.API)
	internalSrv := httptest.NewServer(assembly.Internal.Handler)

	t.Cleanup(func() {
		internalSrv.Close()
		httpSrv.Close()
		cancel()
		select {
		case <-listening:
		case <-time.After(2 * time.Second):
			t.Log("the machine-facing listener did not stop within 2s")
		}
	})

	return &Product{
		clock:        clock,
		t:            t,
		assembly:     assembly,
		HTTP:         httpSrv,
		Internal:     internalSrv,
		QUICAddr:     quicAddr,
		hardware:     hardware,
		readingStore: readingStore,
	}
}

// publishReadings makes everything written to the numeric store queryable immediately.
func (p *Product) publishReadings() {
	p.t.Helper()
	if p.readingStore == nil {
		return
	}
	require.NoError(p.t, p.readingStore.Flush(context.Background()))
}

// seriesHeld counts the series the store holds for one machine over a window, read past the
// product's own API so an erased machine's readings are still visible to the test.
func (p *Product) seriesHeld(tenant uuid.UUID, device uuid.UUID, from, to time.Time) int {
	p.t.Helper()
	require.NotNil(p.t, p.readingStore, "the product runs without a metrics store")
	series, err := p.readingStore.Export(context.Background(), tenant,
		`{device_id="`+device.String()+`"}`, from, to)
	require.NoError(p.t, err)
	return len(series)
}

// arrangeTenantContext is the database context of the arrangement helpers.
func arrangeTenantContext() context.Context {
	return dbtx.WithDefaultTenant(context.Background(), false)
}

// arrangeCustomer names a customer. The first call renames the default customer that a
// registering machine lands in; later calls create further customers.
func (p *Product) arrangeCustomer(name string) uuid.UUID {
	p.t.Helper()
	ctx := arrangeTenantContext()

	if p.firstCustomerClaimed {
		return testutil.SeedOrganization(p.t, ctx, p.assembly.Store, name)
	}
	p.firstCustomerClaimed = true

	existing, err := p.assembly.Organizations.EnsureDefault(ctx)
	require.NoError(p.t, err)
	require.NoError(p.t, p.assembly.Organizations.Rename(ctx, existing, name))
	return existing
}

// arrangeMachines files count offline machines under customer in ctx's tenant and returns their
// numbers; a customer of uuid.Nil is the tenant's own.
func (p *Product) arrangeMachines(ctx context.Context, customer uuid.UUID, count int) map[uuid.UUID]bool {
	p.t.Helper()
	arranged := make(map[uuid.UUID]bool, count)
	for range count {
		arranged[testutil.SeedDeviceIn(p.t, ctx, p.assembly.Store, customer, uuid.Nil).ID] = true
	}
	return arranged
}

// deviceRow reads a machine's row straight from the database.
// observer is an administrator of the installation, who sees every customer's machines.
func (p *Product) observer() *Technician {
	p.observerOnce.Do(func() { p.observing = p.Administrator(uuid.Nil) })
	return p.observing
}

// shown is the row an administrator reads for one machine, and whether there is one; a failed
// read shows nothing, so a poll asks again.
func (p *Product) shown(id uuid.UUID) (deviceSummary, bool) {
	var row deviceSummary
	reply := p.observer().Get("/api/v1/devices/" + id.String())
	if reply.Status != http.StatusOK || json.Unmarshal(reply.Body, &row) != nil {
		return deviceSummary{}, false
	}
	return row, true
}

// managedHardware stands in for Intel management hardware, recording the actions it receives.
type managedHardware struct {
	connected map[uuid.UUID]bool
	actions   []hardwareAction
}

// hardwareAction is one power instruction sent to a machine's management controller.
type hardwareAction struct {
	Device uuid.UUID
	Action int
}

func newManagedHardware() *managedHardware {
	return &managedHardware{connected: map[uuid.UUID]bool{}}
}

// arrangeReachable marks a machine's management controller as connected to the MPS listener.
func (h *managedHardware) arrangeReachable(id uuid.UUID) { h.connected[id] = true }

func (h *managedHardware) PowerAction(_ context.Context, id uuid.UUID, action int) error {
	if !h.connected[id] {
		return amt.ErrDeviceNotConnected
	}
	h.actions = append(h.actions, hardwareAction{Device: id, Action: action})
	return nil
}

func (h *managedHardware) QueryDeviceInfo(_ context.Context, id uuid.UUID) (*wsman.DeviceInfo, error) {
	if !h.connected[id] {
		return nil, amt.ErrDeviceNotConnected
	}
	return &wsman.DeviceInfo{}, nil
}

func (h *managedHardware) ConnectedDeviceCount() int { return len(h.connected) }
