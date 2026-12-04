package main

import (
	"time"
)

func validRunInputs() RunInputs {
	start := time.Date(2026, 8, 21, 2, 0, 0, 0, time.UTC)
	return RunInputs{
		Profile: &Profile{
			Safety: Safety{MaxNodeCPUPercent: 85, MaxNodeMemoryPercent: 90, MaxErrorRate: 0.05},
		},
		ExpectedScenarios: []string{"api-baseline", "concurrent-agents", "relay-throughput", "quic-agents"},
		ProducedScenarios: []string{"api-baseline", "concurrent-agents", "relay-throughput", "quic-agents"},
		Headroom:          Headroom{Measured: true, Scope: headroomScopeGenerator, CPUHeadroomPercent: 60, MemoryUsedPercent: 45},
		Phases: []PhaseResult{{
			Name:                           "steady",
			StartedAt:                      start,
			FinishedAt:                     start.Add(time.Minute),
			OfferedAgentArrivalsPerSecond:  5,
			AchievedAgentArrivalsPerSecond: 4.9,
			ErrorRate:                      0.001,
		}},
	}
}

// classify applies one change to a healthy run and returns the verdict.
func classify(mutate func(*RunInputs)) Verdict {
	in := validRunInputs()
	if mutate != nil {
		mutate(&in)
	}
	return Classify(in)
}
