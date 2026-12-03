package main

import (
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/volchanskyi/opengate/server/internal/stunhelper"
)

// fakeHelper is a helper on loopback answering through the server's own responder. It drops the
// first packet from each port it is told to, and records every port it heard from.
type fakeHelper struct {
	conn     *net.UDPConn
	answer   bool
	dropOnce bool

	mu      sync.Mutex
	packets int
	ports   map[uint16]int
}

func startFakeHelper(t *testing.T, answer, dropOnce bool) *fakeHelper {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	h := &fakeHelper{conn: conn, answer: answer, dropOnce: dropOnce, ports: map[uint16]int{}}
	responder := stunhelper.New(stunhelper.DefaultLimits)
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := conn.ReadFromUDPAddrPort(buf)
			if err != nil {
				return
			}
			h.mu.Lock()
			h.packets++
			h.ports[from.Port()]++
			first := h.ports[from.Port()] == 1
			h.mu.Unlock()
			if !h.answer || (h.dropOnce && first) {
				continue
			}
			if reply, _ := responder.Answer(buf[:n], from, time.Now()); reply != nil {
				_, _ = conn.WriteToUDPAddrPort(reply, from)
			}
		}
	}()
	t.Cleanup(func() { _ = conn.Close() })
	return h
}

func (h *fakeHelper) addr() *net.UDPAddr { return h.conn.LocalAddr().(*net.UDPAddr) }
