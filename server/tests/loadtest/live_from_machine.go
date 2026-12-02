package main

import (
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/volchanskyi/opengate/server/internal/protocol"
)

// liveOnTime is how long after the second a live window was due to leave its confirmation may come
// back and the window still count as on time.
const liveOnTime = 5 * time.Second

// LiveFromMachine is the live windows the machines sent whose answer fell due while they listened,
// how many the server confirmed, and how many within 5 s of the second each was due to leave.
type LiveFromMachine struct {
	Sent              int64 `json:"sent"`
	Confirmed         int64 `json:"confirmed"`
	WithinFiveSeconds int64 `json:"within_five_seconds"`
	// Phases is the same count for each phase of the walk, a window counted in the phase it was due in.
	Phases []LivePhaseCount `json:"phases,omitempty"`
}

// LivePhaseCount is one phase's share of the machines' count of their live windows.
type LivePhaseCount struct {
	Phase             string `json:"phase"`
	Sent              int64  `json:"sent"`
	Confirmed         int64  `json:"confirmed"`
	WithinFiveSeconds int64  `json:"within_five_seconds"`
}

// Share is the part of the phase's windows sent that were confirmed on time.
func (l LivePhaseCount) Share() float64 {
	return LiveFromMachine{Sent: l.Sent, WithinFiveSeconds: l.WithinFiveSeconds}.Share()
}

// Share is the part of the windows sent that were confirmed on time.
func (l LiveFromMachine) Share() float64 {
	if l.Sent <= 0 {
		return 0
	}
	return float64(l.WithinFiveSeconds) / float64(l.Sent)
}

// liveCount is one count of live windows: sent, confirmed, and confirmed on time.
type liveCount struct{ sent, confirmed, within atomic.Int64 }

// add counts one window whose answer fell due, confirmed or not, and on time or not.
func (c *liveCount) add(confirmed, onTime bool) {
	c.sent.Add(1)
	if confirmed {
		c.confirmed.Add(1)
	}
	if onTime {
		c.within.Add(1)
	}
}

// livePhase is a phase of the walk and the second it began.
type livePhase struct {
	name  string
	began int64
	count liveCount
}

// liveTally is the fleet's count of its live windows, as the machines saw their answers, in all
// and by the phase each window was due in.
type liveTally struct {
	liveCount
	mu     sync.Mutex
	phases []*livePhase
}

// enter marks the walk's phase name as begun at at; windows due from then count in it.
func (t *liveTally) enter(name string, at time.Time) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.phases = append(t.phases, &livePhase{name: name, began: at.Unix()})
}

// phaseAt is the phase a window due at due counts in: the last to begin by then, or nil before any.
func (t *liveTally) phaseAt(due int64) *livePhase {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i := len(t.phases) - 1; i >= 0; i-- {
		if t.phases[i].began <= due {
			return t.phases[i]
		}
	}
	return nil
}

// record counts the window due at due in the total and in its phase.
func (t *liveTally) record(due int64, confirmed, onTime bool) {
	t.add(confirmed, onTime)
	if phase := t.phaseAt(due); phase != nil {
		phase.count.add(confirmed, onTime)
	}
}

// count is the tally for the bundle, or nil where no window was counted.
func (t *liveTally) count() *LiveFromMachine {
	if t == nil || t.sent.Load() == 0 {
		return nil
	}
	out := &LiveFromMachine{Sent: t.sent.Load(), Confirmed: t.confirmed.Load(), WithinFiveSeconds: t.within.Load()}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, phase := range t.phases {
		out.Phases = append(out.Phases, LivePhaseCount{
			Phase: phase.name, Sent: phase.count.sent.Load(),
			Confirmed: phase.count.confirmed.Load(), WithinFiveSeconds: phase.count.within.Load(),
		})
	}
	return out
}

// liveWindows is one connection's live windows awaiting confirmation, by the second each was due.
type liveWindows struct {
	tally   *liveTally
	waiting map[int64]struct{}
}

func newLiveWindows(tally *liveTally) *liveWindows {
	return &liveWindows{tally: tally, waiting: map[int64]struct{}{}}
}

// sent records a window due at the second due.
func (w *liveWindows) sent(due int64) {
	w.waiting[due] = struct{}{}
}

// sendDue writes every window due by now, each stamped the second it was due so one the loop was
// late for still goes, and returns when the next is due.
func (w *liveWindows) sendDue(codec *protocol.Codec, out io.Writer, next time.Time, every time.Duration) (time.Time, error) {
	for !time.Now().Before(next) {
		if err := sendLiveWindow(codec, out, next.Unix()); err != nil {
			return next, err
		}
		w.sent(next.Unix())
		next = next.Add(every)
	}
	return next, nil
}

// confirmed counts the window due at due, its confirmation arriving at at.
func (w *liveWindows) confirmed(due int64, at time.Time) {
	if _, ok := w.waiting[due]; !ok || w.tally == nil {
		return
	}
	delete(w.waiting, due)
	w.tally.record(due, true, !at.After(onTimeUntil(due)))
}

// close counts each window whose confirmation fell due by at and never came as a miss; one still
// within its 5 s is left out.
func (w *liveWindows) close(at time.Time) {
	if w.tally == nil {
		return
	}
	for due := range w.waiting {
		if at.After(onTimeUntil(due)) {
			w.tally.record(due, false, false)
		}
	}
	clear(w.waiting)
}

// onTimeUntil is the last moment a confirmation of the window due at due counts as on time.
func onTimeUntil(due int64) time.Time {
	return time.Unix(due, 0).Add(liveOnTime)
}

// writeLiveFromMachine prints the machines' account of the run's live windows, in all and by
// phase; nil prints nothing.
func writeLiveFromMachine(w io.Writer, l *LiveFromMachine) {
	if l == nil {
		return
	}
	_, _ = fmt.Fprintf(w, "Live (sent): %d of %d live windows confirmed within 5s (%.2f%%), %d confirmed\n",
		l.WithinFiveSeconds, l.Sent, l.Share()*100, l.Confirmed)
	for _, phase := range l.Phases {
		_, _ = fmt.Fprintf(w, "Live (sent), %s: %d of %d within 5s (%.2f%%), %d confirmed\n",
			phase.Phase, phase.WithinFiveSeconds, phase.Sent, phase.Share()*100, phase.Confirmed)
	}
}
