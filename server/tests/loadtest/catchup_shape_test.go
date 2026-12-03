package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/volchanskyi/opengate/server/internal/protocol"
)

func TestAnHourGapIsEveryVitalReadingOfEveryClosedMinute(t *testing.T) {
	now := time.Date(2026, 11, 8, 12, 30, 17, 0, time.UTC)

	batches := gapBatches(time.Hour, now, 1000)

	var all []protocol.BackfillSample
	for _, batch := range batches {
		assert.LessOrEqual(t, len(batch), 1000, "a batch holds at most what a machine sends at once")
		all = append(all, batch...)
	}
	require.Len(t, all, 60*len(defaultMetricDimNames), "one reading per vital per minute of the hour")
	assert.Len(t, batches, 2)

	closed := now.Truncate(time.Minute).Unix()
	seen := map[[2]any]bool{}
	for _, s := range all {
		assert.Less(t, s.TS, closed, "the minute still running is never sent")
		assert.GreaterOrEqual(t, s.TS, closed-3600)
		assert.Zero(t, s.TS%60, "each reading sits on its minute")
		key := [2]any{s.Name, s.TS}
		assert.False(t, seen[key], "no reading is sent twice")
		seen[key] = true
	}
}

func TestEachBatchEndsAtTheNewestMinuteItCarries(t *testing.T) {
	now := time.Date(2026, 11, 8, 12, 30, 0, 0, time.UTC)
	for _, batch := range gapBatches(10*time.Minute, now, 50) {
		newest := batch[0].TS
		for _, s := range batch {
			newest = max(newest, s.TS)
		}
		assert.Equal(t, newest, batch[len(batch)-1].TS, "the cursor a batch is confirmed at is its newest reading")
	}
}

func TestNoGapPlansNoBatch(t *testing.T) {
	assert.Empty(t, gapBatches(0, time.Now(), 1000))
	assert.Empty(t, gapBatches(30*time.Second, time.Now(), 1000), "less than a closed minute is nothing to catch up")
}
