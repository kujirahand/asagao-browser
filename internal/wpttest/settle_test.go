//go:build wpt

package wpttest

import (
	"testing"
	"time"
)

// TestSettleTracker exercises the collection settling rules used by
// runFile: the completion callback settles immediately, a stable
// result count settles after stableFor, continued changes keep the
// wait alive, and maxWait caps the wait (reported as capped).
func TestSettleTracker(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	newTracker := func() *settleTracker {
		tr := newSettleTracker(base)
		tr.stableFor = 3 * time.Second
		tr.maxWait = 30 * time.Second
		return tr
	}

	t.Run("done settles immediately", func(t *testing.T) {
		tr := newTracker()
		settled, capped := tr.observe(base, 0, true)
		if !settled || capped {
			t.Fatalf("observe(done) = (%v, %v), want (true, false)", settled, capped)
		}
	})

	t.Run("stable count settles after stableFor", func(t *testing.T) {
		tr := newTracker()
		if settled, _ := tr.observe(base, 5, false); settled {
			t.Fatal("settled on first sample")
		}
		if settled, _ := tr.observe(base.Add(2*time.Second), 5, false); settled {
			t.Fatal("settled before stableFor elapsed")
		}
		settled, capped := tr.observe(base.Add(3*time.Second), 5, false)
		if !settled || capped {
			t.Fatalf("observe(stable) = (%v, %v), want (true, false)", settled, capped)
		}
	})

	t.Run("changing count keeps waiting", func(t *testing.T) {
		tr := newTracker()
		tr.observe(base, 0, false)
		// The count changes every 2s, so it never stays stable for
		// stableFor even well past the old fixed 3s grace period.
		for i := 1; i <= 5; i++ {
			at := base.Add(time.Duration(2*i) * time.Second)
			if settled, _ := tr.observe(at, i, false); settled {
				t.Fatalf("settled at %v while count kept changing", at)
			}
		}
		// Once changes stop, it settles stableFor after the last one.
		settled, capped := tr.observe(base.Add(13*time.Second), 5, false)
		if !settled || capped {
			t.Fatalf("observe(after changes) = (%v, %v), want (true, false)", settled, capped)
		}
	})

	t.Run("maxWait caps the wait", func(t *testing.T) {
		tr := newTracker()
		tr.observe(base, 0, false)
		// Changes keep arriving but the cap still ends the wait.
		settled, capped := tr.observe(base.Add(30*time.Second), 42, false)
		if !settled || !capped {
			t.Fatalf("observe(at cap) = (%v, %v), want (true, true)", settled, capped)
		}
	})

	t.Run("no results still settles", func(t *testing.T) {
		tr := newTracker()
		tr.observe(base, 0, false)
		settled, capped := tr.observe(base.Add(3*time.Second), 0, false)
		if !settled || capped {
			t.Fatalf("observe(zero stable) = (%v, %v), want (true, false)", settled, capped)
		}
	})
}
