//go:build browser

package viewer

import (
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

func TestViewportFor(t *testing.T) {
	got := viewportFor(1600, 1000, 2)
	if got != (giobackend.Viewport{Width: 800, Height: 500}) {
		t.Errorf("viewportFor = %+v", got)
	}
	if got := viewportFor(0, 100, 1); got != (giobackend.Viewport{}) {
		t.Errorf("empty area = %+v", got)
	}
}

// Issue #347: a resize relays the page only after the size settles.
func TestViewportTrackerDebounce(t *testing.T) {
	var tr viewportTracker
	t0 := time.Unix(100, 0)
	a := giobackend.Viewport{Width: 800, Height: 600}
	b := giobackend.Viewport{Width: 1000, Height: 600}
	if ok, _ := tr.due(giobackend.Viewport{}, a, t0); !ok {
		t.Fatal("A4 page should relayout at once")
	}
	if ok, at := tr.due(a, a, t0); ok || !at.IsZero() {
		t.Fatal("unchanged size should not relayout")
	}
	ok, at := tr.due(a, b, t0)
	if ok || !at.Equal(t0.Add(relayoutDelay)) {
		t.Fatalf("new size: ok=%v at=%v", ok, at)
	}
	if ok, _ := tr.due(a, b, t0.Add(relayoutDelay/2)); ok {
		t.Fatal("relayout before the size settled")
	}
	if ok, _ := tr.due(a, b, t0.Add(relayoutDelay)); !ok {
		t.Fatal("no relayout after the size settled")
	}
}
