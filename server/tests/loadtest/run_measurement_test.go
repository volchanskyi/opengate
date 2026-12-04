package main

import (
	"time"
)

// measuredRun is a run with every reading a bundle needs, so a case can break exactly one.
func measuredRun() runBundleInputs {
	return runBundleInputs{
		Results:    harnessResults(),
		StartedAt:  time.Date(2026, 8, 21, 2, 0, 0, 0, time.UTC),
		Total:      3 * time.Second,
		AgentCount: 3,
		Target:     "opengate-staging-server:9090",
		Commit:     "0b5d1f2c3a4e5d6f7089abcdef0123456789abcd",
		TargetShape: Fingerprint{
			Kind:        "system-under-test",
			Description: "compose stack, 0.5 processors",
			CPUs:        0.5,
			MemoryBytes: 384 << 20,
		},
		GeneratorShape: Fingerprint{
			Kind:        "github-hosted-runner",
			Description: "ubuntu24",
			CPUs:        4,
			MemoryBytes: 16_766_414_848,
			DiskBytes:   15_032_385_536,
		},
		Headroom: Headroom{Measured: true, Scope: headroomScopeGenerator, CPUHeadroomPercent: 72, MemoryUsedPercent: 18},
	}
}
