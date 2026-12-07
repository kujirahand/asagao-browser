//go:build browser

package viewer

import (
	"math"
	"testing"

	"gioui.org/io/key"
)

func TestScaleScrollDelta(t *testing.T) {
	tests := []struct {
		name    string
		d       float32
		pxPerDp float32
		want    float32
	}{
		{"one notch", 10, 1, 60},
		{"three notches", 30, 1, 180},
		{"negative notch", -10, 1, -60},
		{"negative notches", -20, 1, -120},
		{"continuous delta unchanged", 7.3, 1, 7.3},
		{"continuous negative unchanged", -3.5, 1, -3.5},
		{"zero", 0, 1, 0},
		{"one notch at 2x", 20, 2, 120},
		{"two notches at 2x", 40, 2, 240},
		{"continuous at 2x unchanged", 7.3, 2, 7.3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scaleScrollDelta(tt.d, tt.pxPerDp)
			if math.Abs(float64(got-tt.want)) > 1e-4 {
				t.Errorf("scaleScrollDelta(%v, %v) = %v, want %v", tt.d, tt.pxPerDp, got, tt.want)
			}
		})
	}
}

func TestScrollActionForKey(t *testing.T) {
	tests := []struct {
		name string
		key  key.Name
		mods key.Modifiers
		want scrollAction
	}{
		{"end", key.NameEnd, 0, scrollEnd},
		{"home", key.NameHome, 0, scrollHome},
		{"page down", key.NamePageDown, 0, scrollPageDown},
		{"page up", key.NamePageUp, 0, scrollPageUp},
		{"shift page down", key.NamePageDown, key.ModShift, scrollPageDown},
		{"space", key.NameSpace, 0, scrollPageDown},
		{"shift space", key.NameSpace, key.ModShift, scrollPageUp},
		{"down arrow", key.NameDownArrow, 0, scrollLineDown},
		{"up arrow", key.NameUpArrow, 0, scrollLineUp},
		{"shift down arrow", key.NameDownArrow, key.ModShift, scrollNone},
		{"shift end", key.NameEnd, key.ModShift, scrollNone},
		{"ctrl end", key.NameEnd, key.ModCtrl, scrollNone},
		{"cmd down", key.NameDownArrow, key.ModCommand, scrollNone},
		{"alt space", key.NameSpace, key.ModAlt, scrollNone},
		{"ctrl space", key.NameSpace, key.ModCtrl, scrollNone},
		{"letter", key.Name("A"), 0, scrollNone},
		{"left arrow", key.NameLeftArrow, 0, scrollNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := scrollActionForKey(tt.key, tt.mods); got != tt.want {
				t.Errorf("scrollActionForKey(%q, %v) = %v, want %v", tt.key, tt.mods, got, tt.want)
			}
		})
	}
}

func TestScrollTarget(t *testing.T) {
	const viewH, maxScroll = 500, 2000
	tests := []struct {
		name string
		a    scrollAction
		cur  int
		want int
	}{
		{"end", scrollEnd, 100, maxScroll},
		{"home", scrollHome, 900, 0},
		{"page down", scrollPageDown, 100, 100 + 450},
		{"page up", scrollPageUp, 1000, 1000 - 450},
		{"line down", scrollLineDown, 100, 148},
		{"line up", scrollLineUp, 100, 52},
		{"page up clamps at 0", scrollPageUp, 100, 0},
		{"line up clamps at 0", scrollLineUp, 10, 0},
		{"page down clamps at max", scrollPageDown, 1900, maxScroll},
		{"line down clamps at max", scrollLineDown, 1990, maxScroll},
		{"none keeps position", scrollNone, 700, 700},
		{"out of range cur is clamped", scrollNone, 5000, maxScroll},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := scrollTarget(tt.a, tt.cur, viewH, maxScroll); got != tt.want {
				t.Errorf("scrollTarget(%v, %d) = %d, want %d", tt.a, tt.cur, got, tt.want)
			}
		})
	}
	if got := scrollTarget(scrollPageDown, 0, viewH, 0); got != 0 {
		t.Errorf("no overflow: got %d, want 0", got)
	}
}
