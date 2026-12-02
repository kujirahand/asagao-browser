//go:build browser

package viewer

import (
	"testing"
	"time"
)

func TestNavLoopGuardTripsAfterMax(t *testing.T) {
	var g navLoopGuard
	t0 := time.Unix(1000, 0)
	for i := 0; i < navLoopMax; i++ {
		if !g.allow(t0.Add(time.Duration(i) * time.Second)) {
			t.Fatalf("navigation %d suppressed, want allowed", i+1)
		}
	}
	if g.allow(t0.Add(navLoopMax * time.Second)) {
		t.Fatal("navigation beyond the limit allowed, want suppressed")
	}
}

func TestNavLoopGuardCooldown(t *testing.T) {
	var g navLoopGuard
	t0 := time.Unix(1000, 0)
	for i := 0; i < navLoopMax; i++ {
		g.allow(t0)
	}
	trip := t0.Add(time.Second)
	if g.allow(trip) {
		t.Fatal("limit exceeded but allowed")
	}
	if g.allow(trip.Add(navLoopCooldown - time.Millisecond)) {
		t.Error("allowed during cooldown")
	}
	// After the cooldown the old burst has also left the window.
	if !g.allow(t0.Add(navLoopWindow + navLoopCooldown)) {
		t.Error("still suppressed after cooldown")
	}
}

func TestNavLoopGuardResetClearsSuppression(t *testing.T) {
	var g navLoopGuard
	t0 := time.Unix(1000, 0)
	for i := 0; i < navLoopMax; i++ {
		g.allow(t0)
	}
	if g.allow(t0) {
		t.Fatal("limit exceeded but allowed")
	}
	g.reset()
	if !g.allow(t0) {
		t.Error("suppressed right after reset")
	}
}

func TestNavLoopGuardAllowedAtSuppressedUntil(t *testing.T) {
	var g navLoopGuard
	t0 := time.Unix(1000, 0)
	for i := 0; i < navLoopMax; i++ {
		g.allow(t0)
	}
	if g.allow(t0) {
		t.Fatal("limit exceeded but allowed")
	}
	if !g.allow(t0.Add(navLoopCooldown)) {
		t.Error("suppressed exactly at suppressedUntil, want allowed")
	}
}

func TestNavLoopGuardSlowNavigationsAlwaysAllowed(t *testing.T) {
	var g navLoopGuard
	now := time.Unix(1000, 0)
	for i := 0; i < 50; i++ {
		if !g.allow(now) {
			t.Fatalf("slow navigation %d suppressed", i+1)
		}
		now = now.Add(navLoopWindow / 2)
	}
}

func TestNavLoopGuardWindowSlides(t *testing.T) {
	var g navLoopGuard
	t0 := time.Unix(1000, 0)
	for i := 0; i < navLoopMax; i++ {
		if !g.allow(t0) {
			t.Fatalf("navigation %d suppressed", i+1)
		}
	}
	// Exactly one window later the earlier burst no longer counts.
	if !g.allow(t0.Add(navLoopWindow)) {
		t.Error("suppressed after the window passed")
	}
}
