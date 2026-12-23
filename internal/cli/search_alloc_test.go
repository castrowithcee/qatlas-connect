package cli

import (
	"math"
	"runtime"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
)

// A search that copies the provider metadata and descriptor of every tool it looks at allocates about
// 35,000 bytes per registered tool here; the bound stays below a third of that. It counts bytes, because the
// copies are few but large, and per tool, so that new tools do not use up the margin.
const searchBytesPerTool = 10_000

func TestSearchOverEveryToolStaysWithinAllocationBound(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("QCONNECT_HOME", dir)
	t.Setenv("QCONNECT_CONFIG", "")
	reg := defaultRegistry()
	core := scaleCore(t, reg, writeScaleFixture(t, dir, scaleShape{"allocations", 7, 7, 21}))

	// The smallest of a few runs leaves out what other goroutines happen to allocate meanwhile.
	used := uint64(math.MaxUint64)
	for range 3 {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		found, err := core.Search(application.SearchRequest{Query: "list"})
		runtime.ReadMemStats(&after)
		if err != nil || len(found.Operations) == 0 {
			t.Fatalf("Search() = %d operations, %v", len(found.Operations), err)
		}
		used = min(used, after.TotalAlloc-before.TotalAlloc)
	}
	if bound := uint64(searchBytesPerTool * len(reg.All())); used > bound {
		t.Errorf("a search over every tool allocated %d bytes, more than %d", used, bound)
	}
}
