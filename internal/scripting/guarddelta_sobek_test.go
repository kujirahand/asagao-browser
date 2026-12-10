//go:build asagao_js

package scripting

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestGuardDeltaThrottlesBaselineCollection(t *testing.T) {
	ts := newMemTestSession(t, 32<<20)
	// Just above the limit, below the 128MiB ceiling.
	ts.heapAlloc = func() uint64 { return 33 << 20 }
	var collects atomic.Int64
	ts.collectGC = func() { collects.Add(1) }

	for i := 0; i < 3; i++ {
		g := ts.guardDelta(time.Second)
		g.stop()
	}
	if got := collects.Load(); got != 1 {
		t.Fatalf("forced collections after 3 jobs = %d, want 1", got)
	}

	ts.lastBaselineCollect.Store(0)
	g := ts.guardDelta(time.Second)
	g.stop()
	if got := collects.Load(); got != 2 {
		t.Fatalf("forced collections after the interval elapsed = %d, want 2", got)
	}
}

func TestGuardDeltaCeilingForcesCollection(t *testing.T) {
	ts := newMemTestSession(t, 32<<20)
	ts.heapAlloc = func() uint64 { return 33 << 20 }
	var collects atomic.Int64
	ts.collectGC = func() { collects.Add(1) }

	g := ts.guardDelta(time.Second)
	g.stop()
	if got := collects.Load(); got != 1 {
		t.Fatalf("forced collections after the first job = %d, want 1", got)
	}

	// Above the 128MiB ceiling (32MiB * 4): a collection is forced even
	// though the throttle is active.
	ts.heapAlloc = func() uint64 { return 200 << 20 }
	g = ts.guardDelta(time.Second)
	g.stop()
	if got := collects.Load(); got != 2 {
		t.Fatalf("forced collections at the ceiling = %d, want 2", got)
	}
}
