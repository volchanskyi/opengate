package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/volchanskyi/opengate/server/internal/protocol"
)

func TestRelayRequestIsReadFromTheSessionRequestFrame(t *testing.T) {
	msg := &protocol.ControlMessage{
		Type:     protocol.MsgSessionRequest,
		Token:    "tok",
		RelayURL: "ws://opengate-staging-server:8080/ws/relay/tok",
	}

	req, err := RelayRequestFrom(msg)
	require.NoError(t, err)
	assert.Equal(t, "tok", req.Token)
	assert.Equal(t, "http://opengate-staging-server:8080", req.BaseURL,
		"the relay URL names the server, so the base URL is derived rather than configured separately")
}

func TestRelayRequestRefusesAFrameThatNamesNoSession(t *testing.T) {
	for _, msg := range []*protocol.ControlMessage{
		{Type: protocol.MsgSessionRequest, RelayURL: "ws://server:8080/ws/relay/tok"},
		{Type: protocol.MsgSessionRequest, Token: "tok"},
		{Type: protocol.MsgAgentHeartbeat, Token: "tok", RelayURL: "ws://server:8080/ws/relay/tok"},
	} {
		_, err := RelayRequestFrom(msg)
		assert.Error(t, err)
	}
}

func TestRelayRequestObeysTheTargetAllowlist(t *testing.T) {
	_, err := RelayRequestFrom(&protocol.ControlMessage{
		Type:     protocol.MsgSessionRequest,
		Token:    "tok",
		RelayURL: "ws://opengate-server.opengate.svc.cluster.local:8080/ws/relay/tok",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not an allowed load-test target")
}
