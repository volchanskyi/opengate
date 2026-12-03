package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/volchanskyi/opengate/server/internal/protocol"
)

func TestAnswerLogPull_RepliesToRequest(t *testing.T) {
	codec := &protocol.Codec{}
	req := &protocol.ControlMessage{Type: protocol.MsgRequestDeviceLogs, LogLimit: 50}
	payload, err := codec.EncodeControl(req)
	require.NoError(t, err)

	var in bytes.Buffer
	require.NoError(t, codec.WriteFrame(&in, protocol.FrameControl, payload))

	var out bytes.Buffer
	handled, err := answerLogPull(codec, &in, &out)
	require.NoError(t, err)
	assert.True(t, handled, "a RequestDeviceLogs frame must be answered")

	frameType, respPayload, err := codec.ReadFrame(&out)
	require.NoError(t, err)
	assert.EqualValues(t, protocol.FrameControl, frameType)
	resp, err := codec.DecodeControl(respPayload)
	require.NoError(t, err)
	assert.Equal(t, protocol.MsgDeviceLogsResponse, resp.Type)
	assert.LessOrEqual(t, len(resp.LogEntries), maxSoakLogLines)
}

func TestAnswerLogPull_IgnoresOtherFrames(t *testing.T) {
	codec := &protocol.Codec{}
	other := &protocol.ControlMessage{Type: protocol.MsgAgentHeartbeat, Timestamp: 1}
	payload, err := codec.EncodeControl(other)
	require.NoError(t, err)

	var in bytes.Buffer
	require.NoError(t, codec.WriteFrame(&in, protocol.FrameControl, payload))

	var out bytes.Buffer
	handled, err := answerLogPull(codec, &in, &out)
	require.NoError(t, err)
	assert.False(t, handled, "a non-pull frame is not a raw pull")
	assert.Zero(t, out.Len(), "no reply is written for a non-pull frame")
}

// captureStdout runs fn with os.Stdout redirected and returns what it printed.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	read, write, err := os.Pipe()
	require.NoError(t, err)
	saved := os.Stdout
	os.Stdout = write
	defer func() { os.Stdout = saved }()

	fn()
	require.NoError(t, write.Close())
	out, err := io.ReadAll(read)
	require.NoError(t, err)
	return string(out)
}

func TestTheRegisterLineCarriesTheServersFigureNotTheLocalWrite(t *testing.T) {
	start := time.Unix(1_700_000_000, 0)
	results := []agentResult{
		// A local send buffer accepts a frame in microseconds, so these timings round to nothing.
		{registerDur: 12 * time.Microsecond, arrivedAt: start.Add(100 * time.Millisecond)},
		{registerDur: 9 * time.Microsecond, arrivedAt: start.Add(140 * time.Millisecond)},
	}

	t.Run("the server's histogram is what is printed", func(t *testing.T) {
		reading, err := ParseServerRegistration(sampleMetricsPage)
		require.NoError(t, err)
		require.True(t, reading.Measured())

		out := captureStdout(t, func() {
			reportResults(results, start, time.Minute, len(results), &reading)
		})
		line := resultsLine(t, out, "Register:")
		require.NotEmpty(t, line, "a run the server answered must publish a register line")
		assert.NotContains(t, line, "p50=0s",
			"a figure that cannot move is what this line stopped being")
		assert.Contains(t, line, "p95=")
		assert.Contains(t, line, "p99=")

		assert.NotEmpty(t, resultsLine(t, out, "Connect:"))
		assert.NotEmpty(t, resultsLine(t, out, "Handshake:"))
	})

	t.Run("a run the server did not answer publishes no register line", func(t *testing.T) {
		out := captureStdout(t, func() {
			reportResults(results, start, time.Minute, len(results), nil)
		})
		assert.Empty(t, resultsLine(t, out, "Register:"),
			"an absent figure is honest; the local write under registration's name is not")
	})

	t.Run("a server that saw no registration publishes no register line", func(t *testing.T) {
		out := captureStdout(t, func() {
			reportResults(results, start, time.Minute, len(results), &ServerRegistration{})
		})
		assert.Empty(t, resultsLine(t, out, "Register:"),
			"a run that measured nothing must not read as a run that measured zero milliseconds")
	})
}

// resultsLine returns the results-block line starting with prefix, or "".
func resultsLine(t *testing.T, out, prefix string) string {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, prefix) {
			return line
		}
	}
	return ""
}

func TestErrorSamplesCountTheKindOfFailureRatherThanTheMachine(t *testing.T) {
	results := []agentResult{
		{err: errors.New(`enroll soak-t0-a11175: Post "http://127.0.0.1:8080/api/v1/enroll/d8c509f3": deadline exceeded`)},
		{err: errors.New(`enroll soak-t0-a12461: Post "http://127.0.0.1:8080/api/v1/enroll/d8c509f3": deadline exceeded`)},
		{err: errors.New(`enroll soak-t0-a14785: Post "http://127.0.0.1:8080/api/v1/enroll/d8c509f3": deadline exceeded`)},
		{err: errors.New("dial soak-t0-a7: no route to host")},
		{},
	}

	printed := captureStdout(t, func() { printErrorSamples(results) })

	assert.Contains(t, printed, "[3x]", "three machines failed the same way and the block says so")
	assert.Contains(t, printed, "enroll", "and names what they were doing")
	assert.Contains(t, printed, "[1x]")
}

func TestErrorSamplesLeadWithTheCommonestKind(t *testing.T) {
	var results []agentResult
	for i := 0; i < 20; i++ {
		results = append(results, agentResult{err: fmt.Errorf("dial soak-t0-a%d: deadline exceeded", i)})
	}
	results = append(results, agentResult{err: errors.New("handshake soak-t0-a99: bad certificate")})

	printed := captureStdout(t, func() { printErrorSamples(results) })

	lines := strings.Split(strings.TrimSpace(printed), "\n")
	require.GreaterOrEqual(t, len(lines), 2)
	assert.Contains(t, lines[1], "[20x]", "the commonest kind is the first one printed")
}

func TestErrorSamplesSayHowMuchTheyLeftOut(t *testing.T) {
	var results []agentResult
	for i := 0; i < 6; i++ {
		results = append(results, agentResult{err: fmt.Errorf("failure of kind %s: nothing", string(rune('a'+i)))})
	}

	printed := captureStdout(t, func() { printErrorSamples(results) })

	assert.Contains(t, printed, "6 kinds", "the block says how many kinds it found")
}
