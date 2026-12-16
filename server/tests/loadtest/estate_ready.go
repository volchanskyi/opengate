package main

import (
	"fmt"
	"sync"
	"time"
)

// estateFiledAnnouncement is the line the run prints once its declared estate has signed in,
// which the in-cluster script waits for before starting the browser-side scenarios.
const estateFiledAnnouncement = "Estate filed"

// estateReady counts the machines that signed in, each in the site its token names, and
// announces the estate once readyAt of them have.
type estateReady struct {
	readyAt int

	mu sync.Mutex
	// arrived is keyed by machine name, so a machine that reconnects counts once.
	arrived   map[string]bool
	announced bool
}

// newEstateReady counts towards readyAt machines, at least one.
func newEstateReady(readyAt int) *estateReady {
	return &estateReady{readyAt: max(readyAt, 1), arrived: map[string]bool{}}
}

// arrive counts one signed-in machine and reports whether it completes the declared level, so the
// caller announces once. A nil estate, for a run with no fixture, announces nothing.
func (e *estateReady) arrive(machine tenantAgent) bool {
	if e == nil {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.arrived[machine.hostname] = true
	if e.announced || len(e.arrived) < e.readyAt {
		return false
	}
	e.announced = true
	return true
}

// arrivalOf composes what happens when a machine arrives: the fleet counts it in its phase and
// the estate counts it towards its announcement. Either half may be nil.
func arrivalOf(noteArrival func(time.Time), ready *estateReady, machine tenantAgent) func(time.Time) {
	return func(dialledAt time.Time) {
		if noteArrival != nil {
			noteArrival(dialledAt)
		}
		if ready.arrive(machine) {
			fmt.Println(estateFiledAnnouncement)
		}
	}
}

// readyLevel is the first phase's level, or the whole estate when no phase connects anybody.
func readyLevel(profile *Profile, estate int) int {
	if profile == nil || len(profile.Phases) == 0 {
		return estate
	}
	if level := profile.Phases[0].ConnectedAgents; level > 0 {
		return level
	}
	return estate
}
