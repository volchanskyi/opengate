package main

import (
	"time"
)

func completeBundle() *Bundle {
	start := time.Date(2026, 8, 21, 2, 0, 0, 0, time.UTC)
	return &Bundle{
		SchemaVersion: bundleSchemaVersion,
		Run: RunIdentity{
			ID:             "run-1",
			Commit:         "deadbeef",
			ProfileName:    "normal",
			ProfileVersion: 1,
			ProfileDigest:  "4f2a9c0d1e7b",
			Family:         FamilyNormal,
			Environment:    EnvStaging,
			StartedAt:      start,
			FinishedAt:     start.Add(6 * time.Minute),
		},
		Target: Fingerprint{
			Kind:        "staging",
			Description: "opengate-staging-server",
			CPUs:        0.25,
			MemoryBytes: 402_653_184,
		},
		Generator: Fingerprint{
			Kind:        "in-cluster-pod",
			Description: "k6 v1.6.1",
			CPUs:        1,
			MemoryBytes: 2_147_483_648,
			DiskBytes:   15_032_385_536,
		},
		Fixture: FixtureCounts{
			Size: FixtureSmall, Tenants: 1, Customers: 5, Sites: 10,
			Users: 20, Devices: 500,
		},
		Phases: []PhaseResult{{
			Name:                             "steady",
			StartedAt:                        start,
			FinishedAt:                       start.Add(5 * time.Minute),
			OfferedAgentArrivalsPerSecond:    5,
			AchievedAgentArrivalsPerSecond:   4.9,
			OfferedOperatorArrivalsPerSecond: 5,
			OfferedConnectedAgents:           500,
			AchievedConnectedAgents:          500,
			ErrorRate:                        0.001,
			ExpectedRejections:               12,
			Faults:                           0,
		}},
		Journeys: []JourneyResult{{
			Name: "device-list", Requests: 1200, ErrorRate: 0, LatencyP95Ms: 88,
		}},
		Observations: []Observation{{
			At: start.Add(time.Minute), Series: "agents_connected", Value: 500,
		}},
		GeneratorHeadroom: Headroom{Measured: true, CPUHeadroomPercent: 55, MemoryUsedPercent: 40},
		Cleanup:           CleanupProof{Verified: true},
		Verdict:           Verdict{Result: ResultValid},
	}
}
