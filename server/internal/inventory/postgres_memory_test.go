package inventory

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fieldChars is the width of a package's name and version in the burst's 1 MiB inventory.
const fieldChars = 255

// bytesAllocatedBy is what fn allocated on the heap.
func bytesAllocatedBy(fn func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// widePackages is an inventory of rows packages whose names and versions fill fieldChars.
func widePackages(rows int, version string) []Component {
	components := make([]Component, rows)
	for i := range components {
		name := fmt.Sprintf("lib-%07d-", i)
		components[i] = Component{
			Kind:    KindPackage,
			Name:    name + strings.Repeat("x", fieldChars-len(name)),
			Version: strings.Repeat(version, fieldChars),
		}
	}
	return components
}

func TestStoringAWholeInventoryTakesAtMostAMebibyte(t *testing.T) {
	repo, ctx, dev := newInventoryFixture(t)
	first := nowSecond()
	replaceOK(t, repo, ctx, dev, first, widePackages(2000, "1"))
	next := widePackages(2000, "2")

	var err error
	used := bytesAllocatedBy(func() { err = repo.Replace(ctx, dev, first.Add(time.Second), next) })

	require.NoError(t, err)
	assert.LessOrEqual(t, used, uint64(1<<20), "storing a 2,000-package inventory took %d bytes", used)
	assert.Len(t, listOK(t, repo, ctx, dev, 0), 2000)
}
