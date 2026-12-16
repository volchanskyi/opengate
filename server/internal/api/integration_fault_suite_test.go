package api_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/volchanskyi/opengate/server/internal/api"
	"github.com/volchanskyi/opengate/server/internal/auth"
	"github.com/volchanskyi/opengate/server/internal/db"
	"github.com/volchanskyi/opengate/server/internal/dbtx"
	"github.com/volchanskyi/opengate/server/internal/faulttest"
	"github.com/volchanskyi/opengate/server/internal/notifications"
	"github.com/volchanskyi/opengate/server/internal/relay"
	"github.com/volchanskyi/opengate/server/internal/testutil"
)

// faultEnv is an in-process server whose Devices and Sessions ports are fault decorators set at
// wiring time.
type faultEnv struct {
	server   *httptest.Server
	store    *db.PostgresStore
	jwt      *auth.JWTConfig
	devices  *faulttest.FaultDevices
	sessions *faulttest.FaultSessions
	token    string
}

func newFaultEnv(t *testing.T) *faultEnv {
	t.Helper()
	store := testutil.NewTestStore(t)
	devices := faulttest.WrapDevices(testutil.NewTestDevices(t, store))
	sessions := faulttest.WrapSessions(testutil.NewTestSessions(t, store))

	jwtCfg := &auth.JWTConfig{
		Secret:   "integration-test-secret-32-bytes!",
		Issuer:   "opengate-integration",
		Duration: 15 * time.Minute,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
	srv := api.NewServer(api.ServerConfig{
		Store:          store,
		Audit:          testutil.NewTestAudit(t, store),
		DeviceUpdates:  testutil.NewTestDeviceUpdates(t, store),
		Enrollment:     testutil.NewTestEnrollment(t, store),
		SecurityGroups: testutil.NewTestSecurityGroups(t, store),
		Devices:        devices,
		Sites:          testutil.NewTestSites(t, store),
		Hardware:       testutil.NewTestHardware(t, store),
		WebPush:        testutil.NewTestWebPush(t, store),
		Sessions:       sessions,
		Users:          testutil.NewTestUsers(t, store),
		JWT:            jwtCfg,
		AMT:            &stubAMT{},
		Relay:          relay.NewRelay(slog.Default()),
		Notifier:       &notifications.NoopNotifier{},
		Logger:         logger,
	})
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	// A token in the seeded default tenant lets the real repository answer 404 for an unknown device.
	token, err := jwtCfg.GenerateToken(uuid.New(), "fault-admin@example.com", true, dbtx.DefaultTenantID)
	require.NoError(t, err)

	return &faultEnv{server: ts, store: store, jwt: jwtCfg, devices: devices, sessions: sessions, token: token}
}

// dialRelay opens one side of a live session; the browser side carries its holder's bearer token.
func (e *faultEnv) dialRelay(ctx context.Context, token, side, bearer string) (*websocket.Conn, *http.Response, error) {
	url := "ws" + strings.TrimPrefix(e.server.URL, "http") + "/ws/relay/" + token + "?side=" + side
	var header http.Header
	if bearer != "" {
		header = http.Header{"Authorization": {"Bearer " + bearer}}
	}
	return websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: header})
}

// getAs sends a GET under bearer and returns the response, whose body the caller closes.
func (e *faultEnv) getAs(t *testing.T, path, bearer string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, e.server.URL+path, nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+bearer)
	resp, err := e.server.Client().Do(req)
	require.NoError(t, err)
	return resp
}

func (e *faultEnv) get(t *testing.T, path string) int {
	t.Helper()
	resp := e.getAs(t, path, e.token)
	require.NoError(t, resp.Body.Close())
	return resp.StatusCode
}

const faultDevicePath = "/api/v1/devices/"

func TestFaultSuite_RepositoryError(t *testing.T) {
	t.Parallel()
	env := newFaultEnv(t)
	env.devices.Arm("Get", faulttest.Spec{Action: faulttest.ActionError})

	code := env.get(t, faultDevicePath+uuid.NewString())
	assert.Equal(t, http.StatusInternalServerError, code)
}

func TestFaultSuite_PanicRecovery(t *testing.T) {
	t.Parallel()
	env := newFaultEnv(t)
	env.devices.Arm("Get", faulttest.Spec{Action: faulttest.ActionPanic, Once: true})

	panicked := env.get(t, faultDevicePath+uuid.NewString())
	assert.Equal(t, http.StatusInternalServerError, panicked, "panic must be recovered as 500")

	// The Once fault has cleared, so the next request reaches the real repository.
	survived := env.get(t, faultDevicePath+uuid.NewString())
	assert.Equal(t, http.StatusNotFound, survived, "the next request after a recovered panic must succeed normally")
}

func TestFaultSuite_DelayIsBoundedThenDelegates(t *testing.T) {
	t.Parallel()
	env := newFaultEnv(t)
	const delay = 150 * time.Millisecond
	env.devices.Arm("Get", faulttest.Spec{Action: faulttest.ActionDelay, Delay: delay})

	start := time.Now()
	code := env.get(t, faultDevicePath+uuid.NewString())
	elapsed := time.Since(start)

	assert.Equal(t, http.StatusNotFound, code, "after the delay the real repository answers (unknown device → 404)")
	assert.GreaterOrEqual(t, elapsed, delay, "the response must be delayed by at least the injected delay")
}

func TestFaultSuite_Isolation(t *testing.T) {
	t.Parallel()
	env := newFaultEnv(t)
	env.devices.Arm("Get", faulttest.Spec{Action: faulttest.ActionError})

	var wg sync.WaitGroup
	var faultedCode, healthyCode int
	wg.Add(2)
	go func() {
		defer wg.Done()
		faultedCode = env.get(t, faultDevicePath+uuid.NewString())
	}()
	go func() {
		defer wg.Done()
		healthyCode = env.get(t, "/api/v1/devices")
	}()
	wg.Wait()

	assert.Equal(t, http.StatusInternalServerError, faultedCode, "the faulted Get path returns 500")
	assert.Equal(t, http.StatusOK, healthyCode, "the concurrent unfaulted list path is unaffected")
}

func TestFaultSuite_SlowReadKeepsTheCustomer(t *testing.T) {
	t.Parallel()
	env := newFaultEnv(t)
	ctx := context.Background()

	ownCtx := dbtx.WithDefaultTenant(ctx, false)
	own := testutil.SeedDevice(t, ownCtx, env.store, testutil.SeedSite(t, ownCtx, env.store).ID)
	other := uuid.New()
	testutil.EnsureTenant(t, ctx, env.store, other, "Other customer")
	otherCtx := dbtx.WithTenant(ctx, other, false)
	testutil.SeedDevice(t, otherCtx, env.store, testutil.SeedSite(t, otherCtx, env.store).ID)

	member, err := env.jwt.GenerateToken(uuid.New(), "fault-member@example.com", false, dbtx.DefaultTenantID)
	require.NoError(t, err)
	const delay = 100 * time.Millisecond
	env.devices.Arm("List", faulttest.Spec{Action: faulttest.ActionDelay, Delay: delay})

	start := time.Now()
	resp := env.getAs(t, "/api/v1/devices", member)
	defer resp.Body.Close()
	assert.GreaterOrEqual(t, time.Since(start), delay, "the read must have passed through the fault")
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var listed api.DevicePage
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&listed))
	require.Len(t, listed.Items, 1, "a member sees its own customer's machines and no other customer's")
	assert.Equal(t, own.ID, listed.Items[0].Id)
}

func TestFaultSuite_LiveSessionRefusedAtItsOpening(t *testing.T) {
	t.Parallel()
	env := newFaultEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	scoped := dbtx.WithDefaultTenant(ctx, true)
	user := testutil.SeedUser(t, scoped, env.store)
	machine := testutil.SeedDevice(t, scoped, env.store, testutil.SeedSite(t, scoped, env.store).ID)
	token := testutil.SeedAgentSession(t, scoped, env.store, machine.ID, user.ID).Token
	holder, err := env.jwt.GenerateToken(user.ID, user.Email, user.IsAdmin, user.TenantID)
	require.NoError(t, err)

	env.sessions.Arm("Get", faulttest.Spec{Action: faulttest.ActionError})
	refusedCtx, cancelRefused := context.WithTimeout(ctx, 2*time.Second)
	refused, resp, err := env.dialRelay(refusedCtx, token, "browser", holder)
	cancelRefused()
	if refused != nil {
		_ = refused.CloseNow()
	}
	require.Error(t, err, "a failed session lookup must not open the live session")
	require.NotNil(t, resp, "the opening must be answered, not left waiting: %v", err)
	assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)

	env.sessions.Clear("Get")
	agent, _, err := env.dialRelay(ctx, token, "agent", "")
	require.NoError(t, err)
	defer agent.CloseNow()
	browser, _, err := env.dialRelay(ctx, token, "browser", holder)
	require.NoError(t, err, "the next opening after the fault clears must succeed")
	defer browser.CloseNow()

	require.NoError(t, browser.Write(ctx, websocket.MessageBinary, []byte("ping")))
	_, got, err := agent.Read(ctx)
	require.NoError(t, err)
	assert.Equal(t, []byte("ping"), got)
}
