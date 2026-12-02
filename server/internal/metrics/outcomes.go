package metrics

// Every value of each closed outcome set below is published at zero from start-up,
// so a rate over it counts the first event after a start.

// The outcomes a raw-log pull is recorded under; ok is the audited pull count.
const (
	LogPullOK          = "ok"
	LogPullOffline     = "offline"
	LogPullUnsupported = "unsupported"
	LogPullBusy        = "busy"
	LogPullTimeout     = "timeout"
	LogPullError       = "error"
)

var deviceLogPullOutcomes = []string{
	LogPullOK, LogPullOffline, LogPullUnsupported, LogPullBusy, LogPullTimeout, LogPullError,
}

// DeviceLogPullOutcomes returns the outcomes a raw-log pull is recorded under,
// each published at zero from start-up.
func DeviceLogPullOutcomes() []string {
	return append([]string(nil), deviceLogPullOutcomes...)
}

// The ways a session's direct-link attempt ends, as its browser reports them.
var directLinkOutcomes = []string{"direct", "no_route", "unsupported", "dropped"}

// DirectLinkOutcomes returns the direct-link outcomes counted fleet-wide, each published at zero
// from start-up.
func DirectLinkOutcomes() []string {
	return append([]string(nil), directLinkOutcomes...)
}

// What the helper did with a request: answered it, or dropped it as malformed, past its
// sender's allowance, or past the total allowance.
var helperRequestResults = []string{"answered", "malformed", "address_limit", "total_limit"}

// HelperRequestResults returns what the helper can do with a request, each published at zero
// from start-up.
func HelperRequestResults() []string {
	return append([]string(nil), helperRequestResults...)
}

// alertSuppressionReasons are the reasons an alert that reached the server is
// refused a stored row. The value is the alert store's own outcome.
var alertSuppressionReasons = []string{"organization_ceiling"}

// AlertSuppressionReasons returns the reasons an alert is refused a stored row,
// each published at zero from start-up.
func AlertSuppressionReasons() []string {
	return append([]string(nil), alertSuppressionReasons...)
}

// edgeTelemetryDropReasons are the reasons a connection discards telemetry, spelled where it drops.
var edgeTelemetryDropReasons = []string{
	"payload_too_large", "interval_floor", "tenant_missing", "persist_failed", "persist_slots_full",
	"tombstoned", "unknown_family", "unknown_dim", "invalid_value",
	"empty_summary", "empty_summaries", "empty_dims", "empty_discovery",
	"discovery_payload_too_large", "discovery_interval_floor", "discovery_without_turn",
	"backfill_out_of_retention",
	"alert_payload_too_large", "alert_severity_unknown", "alert_identity_incomplete",
	"alert_rule_unknown", "alert_rule_stopped", "alert_timestamp_out_of_range",
	"alert_evidence_codec_unknown", "alert_evidence_undecodable",
	"alert_organization_unknown", "alert_organization_ceiling", "alert_duplicate",
	"queue_full", "shutting_down", "waited_too_long",
}

// EdgeTelemetryDropReasons returns the reasons telemetry is discarded under, each
// published at zero from start-up.
func EdgeTelemetryDropReasons() []string {
	return append([]string(nil), edgeTelemetryDropReasons...)
}

// edgeTelemetryIngestTypes are the message types a connection counts as
// accepted telemetry. Each is the protocol's own name for the message.
var edgeTelemetryIngestTypes = []string{
	"AgentHealthSummary", "AgentMetricWindow",
	"HealthWindowResponse", "DiscoveryReport", "AgentAlert",
}

// EdgeTelemetryIngestTypes returns the message types counted as ingested
// telemetry, each published at zero from start-up.
func EdgeTelemetryIngestTypes() []string {
	return append([]string(nil), edgeTelemetryIngestTypes...)
}

// backfillGranted is the answer to a request for catch-up permission.
const backfillGranted = "granted"

// backfillAnswers are every answer the server sends a machine catching up, spelled where it
// answers.
var backfillAnswers = []string{
	backfillGranted, "stored",
	"deferred_no_grant", "deferred_busy", "deferred_write_failed", "deferred_refused",
	"deferred_waited_too_long",
}

// BackfillAnswers returns the catch-up answers, each published at zero from start-up.
func BackfillAnswers() []string {
	return append([]string(nil), backfillAnswers...)
}

// The answers an offered alert gets, as the alert-answer counter spells them.
const (
	AlertAnswerStored         = "stored"
	AlertAnswerRefusedForGood = "refused_for_good"
	AlertAnswerTryAgain       = "try_again"
)

var alertAnswers = []string{AlertAnswerStored, AlertAnswerRefusedForGood, AlertAnswerTryAgain}

// ObserveAlertAnswer counts one answer sent to a machine.
func (m *Metrics) ObserveAlertAnswer(answer string) {
	m.AlertAnswersTotal.WithLabelValues(answer).Inc()
}

// The outcomes of a presence sweep, and the places a presence write can fail.
const (
	PresenceSweepOK      = "ok"
	PresenceSweepFailed  = "failed"
	PresenceAtDisconnect = "disconnect"
	PresenceAtSweep      = "sweep"
)

var (
	presenceSweepOutcomes = []string{PresenceSweepOK, PresenceSweepFailed}
	presenceWritePlaces   = []string{PresenceAtDisconnect, PresenceAtSweep}
)

// ObservePresenceSweep counts one sweep under its outcome and the rows it took offline.
func (m *Metrics) ObservePresenceSweep(outcome string, markedOffline int) {
	m.PresenceSweepsTotal.WithLabelValues(outcome).Inc()
	m.PresenceMarkedOfflineTotal.Add(float64(markedOffline))
}

// ObservePresenceWriteFailure counts one failed presence write at the place it failed.
func (m *Metrics) ObservePresenceWriteFailure(at string) {
	m.PresenceWriteFailuresTotal.WithLabelValues(at).Inc()
}

// seedOutcomes publishes every value of every closed set above at zero.
func (m *Metrics) seedOutcomes() {
	for _, outcome := range deviceLogPullOutcomes {
		m.DeviceLogPullsTotal.WithLabelValues(outcome)
	}
	for _, reason := range alertSuppressionReasons {
		m.AlertsSuppressedTotal.WithLabelValues(reason)
	}
	for _, reason := range edgeTelemetryDropReasons {
		m.EdgeTelemetryDropsTotal.WithLabelValues(reason)
	}
	for _, msgType := range edgeTelemetryIngestTypes {
		m.EdgeTelemetryIngestedTotal.WithLabelValues(msgType)
	}
	for _, answer := range backfillAnswers {
		m.EdgeBackfillAnswersTotal.WithLabelValues(answer)
	}
	for _, outcome := range directLinkOutcomes {
		m.DirectLinkOutcomesTotal.WithLabelValues(outcome)
	}
	for _, result := range helperRequestResults {
		m.HelperRequestsTotal.WithLabelValues(result)
	}
	for _, answer := range alertAnswers {
		m.AlertAnswersTotal.WithLabelValues(answer)
	}
	for _, outcome := range presenceSweepOutcomes {
		m.PresenceSweepsTotal.WithLabelValues(outcome)
	}
	for _, at := range presenceWritePlaces {
		m.PresenceWriteFailuresTotal.WithLabelValues(at)
	}
}

// ObserveDirectLinkOutcome counts one session's direct-link outcome.
func (m *Metrics) ObserveDirectLinkOutcome(outcome string) {
	m.DirectLinkOutcomesTotal.WithLabelValues(outcome).Inc()
}

// ObserveHelperRequest counts one request the helper read, by what it did with it.
func (m *Metrics) ObserveHelperRequest(result string) {
	m.HelperRequestsTotal.WithLabelValues(result).Inc()
}
