package main

import (
	"bytes"

	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/volchanskyi/opengate/server/internal/protocol"
)

// pipeStream adapts a read buffer and a write buffer into a soakStream, with a
// no-op read deadline, for exercising the bidirectional backfill drain offline.
type pipeStream struct {
	r io.Reader
	w io.Writer
}

func (p *pipeStream) Read(b []byte) (int, error)  { return p.r.Read(b) }
func (p *pipeStream) Write(b []byte) (int, error) { return p.w.Write(b) }
func (p *pipeStream) SetReadDeadline(time.Time) error {
	return nil
}

// writeControl frames one control message into buf, as the peer would send it.
func writeControl(t *testing.T, codec *protocol.Codec, buf *bytes.Buffer, msg *protocol.ControlMessage) {
	t.Helper()
	payload, err := codec.EncodeControl(msg)
	require.NoError(t, err)
	require.NoError(t, codec.WriteFrame(buf, protocol.FrameControl, payload))
}

// readControl decodes the next framed control message from buf.
func readControl(t *testing.T, codec *protocol.Codec, buf *bytes.Buffer) *protocol.ControlMessage {
	t.Helper()
	frameType, payload, err := codec.ReadFrame(buf)
	require.NoError(t, err)
	require.Equal(t, protocol.FrameControl, frameType)
	msg, err := codec.DecodeControl(payload)
	require.NoError(t, err)
	return msg
}
