package main

import (
	"context"
	"errors"
	"sync"

	"time"
)

type heldStarter struct {
	arrive chan struct{}

	mu      sync.Mutex
	started int
	failAt  map[int]bool
}

func newHeldStarter() *heldStarter {
	return &heldStarter{arrive: make(chan struct{}), failAt: map[int]bool{}}
}

func (h *heldStarter) start(ctx context.Context, index int, presence fleetPresence) agentResult {
	h.mu.Lock()
	h.started++
	fails := h.failAt[index]
	h.mu.Unlock()

	if fails {
		return agentResult{err: errors.New("dial refused")}
	}

	select {
	case <-h.arrive:
	case <-ctx.Done():
		return agentResult{err: ctx.Err()}
	}

	presence.Arrived(time.Now())
	<-ctx.Done()
	presence.Left()
	return agentResult{connectDur: time.Millisecond}
}

func (h *heldStarter) letThemIn() { close(h.arrive) }
