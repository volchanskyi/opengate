package protocol

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGoldenControlRequestDiscoverySlot(t *testing.T) {
	msg := decodeControlFrame(t, "control_request_discovery_slot.bin")
	assert.Equal(t, &ControlMessage{Type: MsgRequestDiscoverySlot}, msg)
}

func TestGoldenAnAgentAdvertisingDiscoveryTurnsIsReadAsOne(t *testing.T) {
	msg := decodeControlFrame(t, "control_agent_register_discovery_turns.bin")
	assert.Equal(t, MsgAgentRegister, msg.Type)
	assert.Equal(t, []AgentCapability{CapDiscovery, CapDiscoveryTurns}, msg.Capabilities)
}

func TestGenerateDiscoveryTurnReverseGoldens(t *testing.T) {
	dir := goldenWriteDir(t)
	codec := &Codec{}
	answers := map[string]*ControlMessage{
		"control_grant_discovery":  {Type: MsgGrantDiscovery},
		"control_defer_discovery":  {Type: MsgDeferDiscovery, RetryAfterSecs: 45},
		"control_discovery_stored": {Type: MsgDiscoveryStored},
		"control_resend_discovery": {Type: MsgResendDiscovery},
	}
	for variant, msg := range answers {
		writeReverseControlFrame(t, dir, codec, variant, msg)
	}

	if !shouldGenerateGolden() {
		for variant := range answers {
			name := "go_" + variant + ".bin"
			require.Equal(t, readGolden(t, name), readFile(t, dir, name),
				"%s drifted from what the encoder writes; regenerate with GENERATE_GOLDEN=1", name)
		}
	}
}
