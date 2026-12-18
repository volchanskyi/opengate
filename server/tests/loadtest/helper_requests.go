package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/stun/v3"
)

// helperRequestsPerAttempt is what one direct-link attempt asks the helper: two sides, each from
// up to three network interfaces.
const helperRequestsPerAttempt = 6

// retransmitSchedule is when an unanswered request is sent again: after rto, then doubling, for
// sends transmissions in all, waiting finalWaits times rto for the last answer.
type retransmitSchedule struct {
	rto        time.Duration
	sends      int
	finalWaits int
}

// rfc8489Schedule is a STUN client's own: seven sends from 500 ms, then sixteen times that.
var rfc8489Schedule = retransmitSchedule{rto: 500 * time.Millisecond, sends: 7, finalWaits: 16}

// HelperCount is what the run's sessions asked the server's helper and what it answered.
type HelperCount struct {
	Asked    int64 `json:"asked"`
	Answered int64 `json:"answered"`
	// Dropped is the server's own count of the packets its helper dropped over the run; nil is
	// unread.
	Dropped *HelperDrops `json:"dropped,omitempty"`
}

// helperRequestsMetric is the server's count of the packets its helper read, by result.
const helperRequestsMetric = "opengate_helper_requests_total"

// HelperDrops is what the server's helper dropped, by why.
type HelperDrops struct {
	AddressLimit int64 `json:"address_limit"`
	TotalLimit   int64 `json:"total_limit"`
	Malformed    int64 `json:"malformed"`
}

// Since is what the helper dropped between before and this reading.
func (d HelperDrops) Since(before HelperDrops) HelperDrops {
	return HelperDrops{
		AddressLimit: d.AddressLimit - before.AddressLimit,
		TotalLimit:   d.TotalLimit - before.TotalLimit,
		Malformed:    d.Malformed - before.Malformed,
	}
}

// capExplains reports whether the helper's per-address allowance accounts for every request left
// unanswered: each one's every send dropped there, and nothing dropped for another reason.
func (h HelperCount) capExplains() bool {
	if h.Dropped == nil || h.Dropped.TotalLimit > 0 || h.Dropped.Malformed > 0 {
		return false
	}
	return (h.Asked-h.Answered)*int64(rfc8489Schedule.sends) <= h.Dropped.AddressLimit
}

// ParseHelperDrops reads the helper's drop counts off the server's metrics page.
func ParseHelperDrops(page string) (HelperDrops, error) {
	var drops HelperDrops
	found := false
	for _, line := range strings.Split(page, "\n") {
		name, labels, value, ok := splitSample(strings.TrimSpace(line))
		if !ok || name != helperRequestsMetric {
			continue
		}
		found = true
		switch labels["result"] {
		case "address_limit":
			drops.AddressLimit = int64(value)
		case "total_limit":
			drops.TotalLimit = int64(value)
		case "malformed":
			drops.Malformed = int64(value)
		}
	}
	if !found {
		return HelperDrops{}, fmt.Errorf("the server's metrics carry no %s", helperRequestsMetric)
	}
	return drops, nil
}

// writeHelperCount prints what the sessions asked the helper and what it answered and dropped.
func writeHelperCount(w io.Writer, h *HelperCount) {
	if h == nil {
		return
	}
	_, _ = fmt.Fprintf(w, "Helper:      %d of %d address requests answered", h.Answered, h.Asked)
	if h.Dropped != nil {
		_, _ = fmt.Fprintf(w, "; dropped %d at its per-address allowance, %d at its total, %d malformed",
			h.Dropped.AddressLimit, h.Dropped.TotalLimit, h.Dropped.Malformed)
	}
	_, _ = fmt.Fprintln(w)
}

// helperTally is the run-wide count every machine's sessions add to.
type helperTally struct {
	asked, answered atomic.Int64
	inFlight        sync.WaitGroup
}

// start asks helpers in the background on schedule, for as long as ctx lasts.
func (t *helperTally) start(ctx context.Context, helpers []*net.UDPAddr, schedule retransmitSchedule) {
	t.inFlight.Add(1)
	go func() {
		defer t.inFlight.Done()
		askHelpers(ctx, helpers, schedule, t)
	}()
}

// settle waits until every request started has been answered or has run out its schedule, so a
// request still waiting is not counted as one that went unanswered.
func (t *helperTally) settle() {
	t.inFlight.Wait()
}

// count is the tally for the bundle beside what the helper dropped, or nil when no session asked,
// which differs from nought of nought.
func (t *helperTally) count(dropped *HelperDrops) *HelperCount {
	if t == nil || t.asked.Load() == 0 {
		return nil
	}
	return &HelperCount{Asked: t.asked.Load(), Answered: t.answered.Load(), Dropped: dropped}
}

// helperAddresses reads the helpers a session request names. They are wire data, so each is held
// to the load targets, as a relay URL is.
func helperAddresses(helpers []string) ([]*net.UDPAddr, error) {
	addrs := make([]*net.UDPAddr, 0, len(helpers))
	for _, helper := range helpers {
		hostPort, ok := strings.CutPrefix(helper, "stun:")
		if !ok {
			return nil, fmt.Errorf("helper %q is not a stun: URL", helper)
		}
		if err := CheckQUICAddress(hostPort); err != nil {
			return nil, err
		}
		addr, err := net.ResolveUDPAddr("udp", hostPort)
		if err != nil {
			return nil, fmt.Errorf("resolve helper %q: %w", helper, err)
		}
		addrs = append(addrs, addr)
	}
	return addrs, nil
}

// askHelpers sends an attempt's Binding requests to each helper, each from a socket of its own as
// a peer's interfaces are, and counts the answers once each is answered or out of schedule.
func askHelpers(ctx context.Context, helpers []*net.UDPAddr, schedule retransmitSchedule, tally *helperTally) {
	var wg sync.WaitGroup
	for _, helper := range helpers {
		for range helperRequestsPerAttempt {
			tally.asked.Add(1)
			wg.Go(func() {
				if askOnce(ctx, helper, schedule) {
					tally.answered.Add(1)
				}
			})
		}
	}
	wg.Wait()
}

// askOnce sends one Binding request on the schedule and reports whether its answer came back.
func askOnce(ctx context.Context, helper *net.UDPAddr, schedule retransmitSchedule) bool {
	conn, err := net.ListenUDP("udp", nil)
	if err != nil {
		return false
	}
	defer func() { _ = conn.Close() }()
	// Closing the socket ends a read still waiting when the session does.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	request, err := stun.Build(stun.TransactionID, stun.BindingRequest)
	if err != nil {
		return false
	}
	buf := make([]byte, 1500)
	wait := schedule.rto
	for send := 1; send <= schedule.sends; send++ {
		if _, err := conn.WriteToUDP(request.Raw, helper); err != nil {
			return false
		}
		if send == schedule.sends {
			wait = schedule.rto * time.Duration(schedule.finalWaits)
		}
		answered, err := awaitAnswer(conn, buf, request.TransactionID, time.Now().Add(wait))
		if answered || err != nil {
			return answered
		}
		wait *= 2
	}
	return false
}

// awaitAnswer reads until the answer to transaction arrives or deadline passes; a read that
// fails for any other reason is returned.
func awaitAnswer(conn *net.UDPConn, buf []byte, transaction [stun.TransactionIDSize]byte, deadline time.Time) (bool, error) {
	if err := conn.SetReadDeadline(deadline); err != nil {
		return false, err
	}
	for {
		n, err := conn.Read(buf)
		var timeout net.Error
		if errors.As(err, &timeout) && timeout.Timeout() {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		reply := stun.Message{Raw: buf[:n]}
		if reply.Decode() == nil && reply.Type == stun.BindingSuccess && reply.TransactionID == transaction {
			return true, nil
		}
	}
}
