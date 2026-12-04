package agentapi

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/volchanskyi/opengate/server/internal/cert"
	"github.com/volchanskyi/opengate/server/internal/notifications"
	"github.com/volchanskyi/opengate/server/internal/protocol"
	"github.com/volchanskyi/opengate/server/internal/relay"
	"github.com/volchanskyi/opengate/server/internal/testutil"
)

func newTestAgentServer(t *testing.T) *AgentServer {
	t.Helper()
	cm, err := cert.NewManager(t.TempDir())
	require.NoError(t, err)
	store := testutil.NewTestStore(t)
	return NewAgentServer(AgentServerConfig{
		Cert:          cm,
		Devices:       testutil.NewTestDevices(t, store),
		Hardware:      testutil.NewTestHardware(t, store),
		DeviceUpdates: testutil.NewTestDeviceUpdates(t, store),
		Relay:         relay.NewRelay(slog.Default()),
		Notifier:      &notifications.NoopNotifier{},
		QuicHost:      "",
		Logger:        testLogger(),
	})
}

func TestServeStopsAndSaysWhyWhenItsPortCloses(t *testing.T) {
	srv := newTestAgentServer(t)
	port, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)

	served := make(chan error, 1)
	go func() { served <- srv.serve(t.Context(), port) }()
	require.NotEmpty(t, srv.Addr())
	require.NoError(t, port.Close())

	select {
	case err := <-served:
		require.ErrorIs(t, err, net.ErrClosed)
	case <-time.After(5 * time.Second):
		t.Fatal("the server and its ready tasks kept serving after their port closed")
	}
}

func TestListenAndServeFreesItsPortWhenItStops(t *testing.T) {
	srv := newTestAgentServer(t)
	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() { served <- srv.ListenAndServe(ctx, "127.0.0.1:0") }()
	addr := srv.Addr()
	require.NotEmpty(t, addr)

	cancel()
	select {
	case err := <-served:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("the server did not stop when its context was cancelled")
	}

	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	require.NoError(t, err)
	again, err := net.ListenUDP("udp", udpAddr)
	require.NoError(t, err, "the stopped server still holds %s", addr)
	require.NoError(t, again.Close())
}

func TestListenAndServeRefusesAnAddressItCannotOpen(t *testing.T) {
	held, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	t.Cleanup(func() { _ = held.Close() })

	tests := []struct {
		name, addr, want string
	}{
		{"an address with no port", "127.0.0.1", "resolve addr"},
		{"a port another socket holds", held.LocalAddr().String(), "listen udp"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := newTestAgentServer(t).ListenAndServe(t.Context(), tt.addr)
			require.ErrorContains(t, err, tt.want)
		})
	}
}

func TestAgentServer_ConnectedAgentCount_ZeroAtStart(t *testing.T) {
	srv := newTestAgentServer(t)
	assert.Equal(t, 0, srv.ConnectedAgentCount())
}

func TestAgentServer_ReconnectRaceCondition(t *testing.T) {
	srv := newTestAgentServer(t)

	deviceID := protocol.DeviceID(uuid.New())
	ctx := context.Background()

	oldConn := &AgentConn{DeviceID: deviceID}
	holdSignedIn(ctx, srv, oldConn, "host")
	assert.Equal(t, 1, srv.ConnectedAgentCount())

	newConn := &AgentConn{DeviceID: deviceID}
	holdSignedIn(ctx, srv, newConn, "host")
	assert.Equal(t, 1, srv.ConnectedAgentCount(),
		"one machine is one machine, however many connections it has open")

	deleted := srv.conns.CompareAndDelete(deviceID, oldConn)
	assert.False(t, deleted, "old connection should NOT delete newer entry")

	got := srv.GetAgent(deviceID)
	require.NotNil(t, got)
	assert.Equal(t, newConn, got, "new connection must survive old defer")

	deleted = srv.conns.CompareAndDelete(deviceID, newConn)
	assert.True(t, deleted, "current connection should be deleted")
	assert.Nil(t, srv.GetAgent(deviceID))
}

func TestAgentServer_ListConnectedAgents(t *testing.T) {
	srv := newTestAgentServer(t)

	assert.Empty(t, srv.ListConnectedAgents())

	d1, d2 := uuid.New(), uuid.New()
	srv.conns.Store(d1, &AgentConn{DeviceID: d1})
	srv.conns.Store(d2, &AgentConn{DeviceID: d2})

	agents := srv.ListConnectedAgents()
	assert.Len(t, agents, 2)
}

func TestAgentServer_DeregisterAgent(t *testing.T) {
	srv := newTestAgentServer(t)

	t.Run("device not connected", func(t *testing.T) {
		srv.DeregisterAgent(context.Background(), uuid.New())
	})

	t.Run("device connected", func(t *testing.T) {
		deviceID := uuid.New()
		var buf bytes.Buffer
		ac := &AgentConn{
			DeviceID: deviceID,
			stream:   &buf,
			codec:    &protocol.Codec{},
			logger:   testLogger(),
		}
		srv.conns.Store(deviceID, ac)

		srv.DeregisterAgent(context.Background(), deviceID)

		_, ok := srv.tombstones.Load(deviceID)
		assert.True(t, ok, "device should be tombstoned")
	})
}

func TestAgentServer_StopsOnContextCancel(t *testing.T) {
	srv := newTestAgentServer(t)

	ctx, cancel := context.WithCancel(context.Background())

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe(ctx, "127.0.0.1:0")
	}()

	cancel()

	err := <-errCh
	if err != nil {
		assert.ErrorIs(t, err, context.Canceled)
	}
}
