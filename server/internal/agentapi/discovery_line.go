package agentapi

import (
	"sync"
	"time"
)

const (
	// discoveryStoresAtOnce is how many machines send an inventory at once.
	discoveryStoresAtOnce = 4
	// discoveryPlaceLapse is how long a granted place waits for its list, the catch-up grant's 60 s.
	discoveryPlaceLapse = 60 * time.Second
)

// discoveryLine lets a set number of connections send an inventory at once; one finding every
// place taken asks again after a random wait. A reconnect neither inherits nor strands a place.
type discoveryLine struct {
	mu      sync.Mutex
	places  int
	now     func() time.Time
	holding map[*AgentConn]discoveryPlace
}

// discoveryPlace is one connection's place: when it was granted, and whether its list arrived.
type discoveryPlace struct {
	granted time.Time
	used    bool
}

func newDiscoveryLine(places int) *discoveryLine {
	return &discoveryLine{
		places:  max(1, places),
		now:     time.Now,
		holding: make(map[*AgentConn]discoveryPlace),
	}
}

// ask grants the connection a place, or grants again the one it holds; with none free it answers
// how many seconds to wait before asking again.
func (l *discoveryLine) ask(machine *AgentConn) (granted bool, wait uint32) {
	l.mu.Lock()
	now := l.now()
	l.lapse(now)
	place, held := l.holding[machine]
	if held || len(l.holding) < l.places {
		if !place.used {
			place.granted = now
		}
		l.holding[machine] = place
		held = true
	}
	l.mu.Unlock()
	if held {
		return true, 0
	}
	return false, discoveryWait()
}

// use marks the connection's place as carrying its list, which keeps it past the lapse; it
// reports false for a connection holding no place, or one that lapsed.
func (l *discoveryLine) use(machine *AgentConn) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lapse(l.now())
	place, held := l.holding[machine]
	if held {
		place.used = true
		l.holding[machine] = place
	}
	return held
}

// lapse frees every place granted discoveryPlaceLapse or more ago whose list never arrived.
func (l *discoveryLine) lapse(now time.Time) {
	for machine, place := range l.holding {
		if !place.used && now.Sub(place.granted) >= discoveryPlaceLapse {
			delete(l.holding, machine)
		}
	}
}

// release frees the connection's place once its inventory is answered or the connection leaves;
// a server keeping no line has nothing to free.
func (l *discoveryLine) release(machine *AgentConn) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.holding, machine)
}

// discoveryWait is a whole number of seconds from one to comeBackWithinSeconds, drawn evenly.
func discoveryWait() uint32 {
	return drawSeconds(1, comeBackWithinSeconds)
}
