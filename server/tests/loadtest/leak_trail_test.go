package main

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mustStacks(t *testing.T, page string) []StackSample {
	t.Helper()
	samples, err := ParseGoroutineStacks(page)
	require.NoError(t, err)
	return samples
}

// goroutinePage is a goroutine profile page with pumps relay pumps beside three other goroutines.
func goroutinePage(pumps int) string {
	return fmt.Sprintf(`goroutine profile: total %d
%d @ 0x43e5ce 0x44e5ed 0x6b0b4d 0x471b61
#	0x43e5cd	runtime.gopark+0x10d	/usr/local/go/src/runtime/proc.go:435
#	0x44e5ec	runtime.chanrecv+0x3ac	/usr/local/go/src/runtime/chan.go:664
#	0x6b0b4c	github.com/volchanskyi/opengate/server/internal/relay.(*Relay).pump+0x2c	/src/server/internal/relay/relay.go:118
#	0x471b60	runtime.goexit+0x0	/usr/local/go/src/runtime/asm_amd64.s:1700

2 @ 0x43e5ce 0x4a1111
#	0x4a1110	net/http.(*conn).serve+0x3f0	/usr/local/go/src/net/http/server.go:2092

1 @ 0x43e5ce
#	0x43e5cd	runtime.gopark+0x10d	/usr/local/go/src/runtime/proc.go:435
`, pumps+3, pumps)
}

func goroutineGrowth(readings ...[]StackSample) []StackGrowth {
	return GrowthAcross("goroutine", "goroutines", readings)
}

func TestGrowthAcrossNamesTheStackThatGrewAndHowOftenItGrew(t *testing.T) {
	first := mustStacks(t, goroutinePage(4))
	middle := mustStacks(t, goroutinePage(16))
	last := mustStacks(t, goroutinePage(28))

	growth := goroutineGrowth(first, middle, last)
	require.NotEmpty(t, growth)

	top := growth[0]
	assert.Equal(t, "goroutine", top.Kind)
	assert.Equal(t, "goroutines", top.Unit)
	assert.Contains(t, top.Site, "relay.(*Relay).pump")
	assert.Equal(t, float64(24), top.Delta)
	assert.Equal(t, float64(4), top.First)
	assert.Equal(t, float64(28), top.Last)
	assert.Equal(t, 2, top.IntervalsGrown)
	assert.Equal(t, 2, top.Intervals)
	assert.NotEmpty(t, top.Frames)
}

func TestGrowthAcrossReportsOnlyWhatGrew(t *testing.T) {
	first := mustStacks(t, goroutinePage(28))
	last := mustStacks(t, goroutinePage(4))

	assert.Empty(t, goroutineGrowth(first, last))
}

func TestGrowthAcrossNeedsTwoReadings(t *testing.T) {
	assert.Empty(t, goroutineGrowth(mustStacks(t, goroutinePage(28))))
}

func TestAStackThatAppearsLaterGrewByAllOfItself(t *testing.T) {
	first := mustStacks(t, `goroutine profile: total 1
1 @ 0x43e5ce
#	0x43e5cd	runtime.gopark+0x10d	/usr/local/go/src/runtime/proc.go:435
`)
	last := mustStacks(t, goroutinePage(28))

	growth := goroutineGrowth(first, last)
	require.NotEmpty(t, growth)
	assert.Contains(t, growth[0].Site, "relay.(*Relay).pump")
	assert.Equal(t, float64(0), growth[0].First)
	assert.Equal(t, float64(28), growth[0].Last)
}
