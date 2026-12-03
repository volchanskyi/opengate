package main

import (
	"bytes"

	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/volchanskyi/opengate/server/internal/protocol"
)

// deadlineBuffer stands in for a QUIC stream; a read past its data reports a timeout.
type deadlineBuffer struct {
	in  *bytes.Buffer
	out *bytes.Buffer
	// drained turns true once a read finds no data left.
	drained bool

	// writeErr is returned by Write, as a QUIC stream does once its peer has died.
	writeErr error
}

func (b *deadlineBuffer) Read(p []byte) (int, error) {
	if b.in.Len() == 0 {
		b.drained = true
		return 0, timeoutError{}
	}
	return b.in.Read(p)
}

func (b *deadlineBuffer) Write(p []byte) (int, error) {
	if b.writeErr != nil {
		return 0, b.writeErr
	}
	return b.out.Write(p)
}

func (b *deadlineBuffer) SetReadDeadline(time.Time) error { return nil }

// timeoutError reports itself as a network timeout.
type timeoutError struct{}

func (timeoutError) Error() string   { return "i/o timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }

// answerSessionRequest hands a held machine one session request and returns what it wrote back.
func answerSessionRequest(relayURL string, helpers []string, opts loadOptions) (*bytes.Buffer, error) {
	out := &bytes.Buffer{}
	err := answerHeldFrame(&protocol.Codec{}, out, &protocol.ControlMessage{
		Type:       protocol.MsgSessionRequest,
		Token:      "tok",
		RelayURL:   relayURL,
		IceServers: helpers,
	}, opts)
	return out, err
}

func TestASessionRequestIsIgnoredUnlessRelayCoverageWasAskedFor(t *testing.T) {
	out, err := answerSessionRequest("ws://localhost:8080/ws/relay/tok", nil, loadOptions{})

	require.NoError(t, err)
	assert.Zero(t, out.Len(), "an unasked-for session must produce no traffic at all")
}

func TestAnUnhandledFrameIsDroppedRatherThanFailingTheRun(t *testing.T) {
	codec := &protocol.Codec{}
	out := &bytes.Buffer{}

	err := answerHeldFrame(codec, out, &protocol.ControlMessage{
		Type: protocol.MsgRequestHardwareReport,
	}, loadOptions{})

	require.NoError(t, err)
	assert.Zero(t, out.Len())
}

func TestAHeldMachineRefusesASessionOnADisallowedTarget(t *testing.T) {
	_, err := answerSessionRequest("ws://opengate-server.opengate.svc.cluster.local:8080/ws/relay/tok", nil,
		loadOptions{relaySessions: true})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not an allowed load-test target")
}

func TestAJoinedSessionAsksTheHelpersItsRequestNames(t *testing.T) {
	helper := startFakeHelper(t, true, false)
	tally := &helperTally{}

	_, err := answerSessionRequest("ws://127.0.0.1:1/ws/relay/tok", []string{"stun:" + helper.addr().String()},
		loadOptions{relaySessions: true, helpers: tally})
	require.NoError(t, err)
	tally.settle()

	assert.Equal(t, &HelperCount{Asked: helperRequestsPerAttempt, Answered: helperRequestsPerAttempt}, tally.count())
}

func TestAHeldMachineRefusesASessionNamingAHelperOutsideTheLoadTargets(t *testing.T) {
	tally := &helperTally{}

	_, err := answerSessionRequest("ws://localhost:8080/ws/relay/tok",
		[]string{"stun:quic.opengate.cloudisland.net:9090"}, loadOptions{relaySessions: true, helpers: tally})

	require.Error(t, err)
	assert.Nil(t, tally.count(), "a refused helper is never asked")
}
