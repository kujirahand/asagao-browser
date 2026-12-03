//go:build browser

package viewer

import (
	"math"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
)

func TestRangeValueAt(t *testing.T) {
	spec := form.RangeSpec{Min: 0, Max: 100, Step: 1}
	// w=160, h=16: d=14, the thumb center travels from x=7 to x=153.
	tests := []struct {
		name string
		x    float64
		want float64
	}{
		{"left of the track", -20, 0},
		{"thumb at the left end", 7, 0},
		{"middle", 80, 50},
		{"quarter", 7 + 0.25*146, 25},
		{"thumb at the right end", 153, 100},
		{"right of the track", 400, 100},
	}
	for _, tc := range tests {
		if got := rangeValueAt(spec, tc.x, 160, 16); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("%s: rangeValueAt(x=%g) = %g, want %g", tc.name, tc.x, got, tc.want)
		}
	}
}

func TestRangeValueAtSnapsAndThumbSize(t *testing.T) {
	spec := form.RangeSpec{Min: 10, Max: 20, Step: 5}
	if got := rangeValueAt(spec, 80, 160, 16); got != 15 {
		t.Errorf("snapped middle = %g, want 15", got)
	}
	// A control shorter than 14pt has a thumb of its own height, so the
	// travel is w - h.
	// Here d=10: x=10 is (10-5)/90 of the way, 5.56, which snaps to 6.
	if got := rangeValueAt(form.RangeSpec{Max: 100, Step: 1}, 10, 100, 10); got != 6 {
		t.Errorf("small thumb value = %g, want 6", got)
	}
	// A control no wider than its thumb cannot move.
	if got := rangeValueAt(form.RangeSpec{Max: 100, Step: 1}, 50, 14, 16); got != 0 {
		t.Errorf("degenerate width value = %g, want 0", got)
	}
	// step=any keeps the fractional position.
	any := form.RangeSpec{Max: 1, Step: 1, StepAny: true}
	if got := rangeValueAt(any, 7+0.3*146, 160, 16); math.Abs(got-0.3) > 1e-9 {
		t.Errorf("step any value = %g, want 0.3", got)
	}
}

func TestSetRangeValue(t *testing.T) {
	n := &dom.Node{Tag: "input", Attr: map[string]string{"type": "range", "min": "0", "max": "10", "value": "5"}}
	if setRangeValue(n, 80, 160, 16) {
		t.Error("pressing at the current value reported a change")
	}
	if !setRangeValue(n, 153, 160, 16) || n.Attr["value"] != "10" {
		t.Errorf("value = %q, want 10", n.Attr["value"])
	}
	if setRangeValue(n, 400, 160, 16) {
		t.Error("dragging past the end reported a change")
	}
	bare := &dom.Node{Tag: "input"}
	if !setRangeValue(bare, 7, 160, 16) || bare.Attr["value"] != "0" {
		t.Errorf("bare value = %q, want 0", bare.Attr["value"])
	}
}
