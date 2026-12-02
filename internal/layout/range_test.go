package layout

import (
	"math"
	"testing"
)

// progressFills returns the progressColor-filled rectangles (the filled part
// of a range track).
func progressFills(pages []*Page) []RectItem {
	var out []RectItem
	for _, r := range allRects(pages) {
		if r.Fill != nil && *r.Fill == progressColor {
			out = append(out, r)
		}
	}
	return out
}

func TestRangeControlAndFill(t *testing.T) {
	// value 25 of 0..100: the thumb center is at d/2 + 0.25*(w-d) with
	// d = 14 and w = 160, so the filled part is 7 + 36.5 wide.
	pages := run(t, `<p><input type="range" value="25"></p>`)
	cs := allControls(pages)
	if len(cs) != 1 || cs[0].Kind != "range" || cs[0].W != 160 || cs[0].H != 16 {
		t.Fatalf("controls = %+v", cs)
	}
	fills := progressFills(pages)
	if len(fills) != 1 {
		t.Fatalf("progress fills = %+v", fills)
	}
	if want := 7 + 0.25*146; math.Abs(fills[0].W-want) > 0.01 || fills[0].H != 4 {
		t.Errorf("fill = %+v, want width %g height 4", fills[0], want)
	}
	if fills[0].RadiusX != [4]float64{2, 2, 2, 2} {
		t.Errorf("fill radius = %v", fills[0].RadiusX)
	}
}

func TestRangeDefaultsToMidpoint(t *testing.T) {
	pages := run(t, `<p><input type="range" min="10" max="20"></p>`)
	fills := progressFills(pages)
	if len(fills) != 1 {
		t.Fatalf("progress fills = %+v", fills)
	}
	if want := 7 + 0.5*146; math.Abs(fills[0].W-want) > 0.01 {
		t.Errorf("fill width = %g, want %g", fills[0].W, want)
	}
}

func TestRangeThumbFollowsValue(t *testing.T) {
	thumbX := func(src string) float64 {
		var x float64
		for _, r := range allRects(run(t, src)) {
			// The outer thumb disc is the 14pt-wide border-colored fill.
			if r.Fill != nil && *r.Fill == ctrlBorderColor && r.W == 14 {
				x = r.X
			}
		}
		return x
	}
	lo := thumbX(`<p><input type="range" value="0"></p>`)
	hi := thumbX(`<p><input type="range" value="100"></p>`)
	if d := hi - lo; math.Abs(d-146) > 0.01 {
		t.Errorf("thumb travel = %g, want 146 (lo=%g hi=%g)", d, lo, hi)
	}
}

func TestRangeTinyHeightDrawsNothing(t *testing.T) {
	pages := run(t, `<p><input type="range" style="width:80px;height:3px"></p>`)
	cs := allControls(pages)
	if len(cs) != 1 || cs[0].Kind != "range" {
		t.Fatalf("controls = %+v", cs)
	}
	if got := progressFills(pages); len(got) != 0 {
		t.Errorf("a range shorter than 4pt drew %+v", got)
	}
}
