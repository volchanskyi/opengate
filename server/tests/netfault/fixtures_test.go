package main

import (
	"net"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// echoServer is a UDP stand-in for the server that sends back whatever it receives.
type echoServer struct {
	conn *net.UDPConn
	mu   sync.Mutex
	seen map[string]int
}

func newEchoServer(t *testing.T) *echoServer {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	e := &echoServer{conn: conn, seen: map[string]int{}}
	go e.serve()
	t.Cleanup(func() { _ = conn.Close() })
	return e
}

func (e *echoServer) serve() {
	buf := make([]byte, readBufferBytes)
	for {
		n, from, err := e.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		e.mu.Lock()
		e.seen[from.String()]++
		e.mu.Unlock()
		_, _ = e.conn.WriteToUDP(append([]byte("echo:"), buf[:n]...), from)
	}
}

func (e *echoServer) addr() *net.UDPAddr { return e.conn.LocalAddr().(*net.UDPAddr) }

func startShaper(t *testing.T, seed uint64) (*Shaper, *net.UDPAddr, *echoServer) {
	t.Helper()
	server := newEchoServer(t)
	shaper, err := NewShaper(Config{
		Listen:     "127.0.0.1:0",
		ServerAddr: server.addr().String(),
		Seed:       seed,
		IdleExpiry: mappingIdleExpiry,
	})
	require.NoError(t, err)
	go shaper.Serve()
	t.Cleanup(shaper.Close)
	return shaper, shaper.ListenAddr(), server
}
