package layout

import (
	"math"
	"testing"
)

// vaRise lays out html and returns how far the text `target` is drawn
// above the text `plain` (the baseline difference, positive = raised).
func vaRise(t *testing.T, html, plain, target string) float64 {
	t.Helper()
	items := textItems(layoutTable(t, html, Options{}))
	return findItemText(t, items, plain).Y - findItemText(t, items, target).Y
}

func TestVerticalAlignShift(t *testing.T) {
	for _, tc := range []struct {
		name, style string
		want        float64
	}{
		{"baseline", "vertical-align: baseline", 0},
		{"default", "", 0},
		{"super", "vertical-align: super", 0.35 * 20},
		{"sub", "vertical-align: sub", -0.2 * 20},
		{"length", "vertical-align: 5pt", 5},
		{"negative length", "vertical-align: -4pt", -4},
		{"percent of line-height", "vertical-align: 50%", 15},
		{"invalid", "vertical-align: bogus", 0},
	} {
		html := `<p style="font-size: 20pt; line-height: 30pt">Plain<span style="` + tc.style + `">Target</span></p>`
		if got := vaRise(t, html, "Plain", "Target"); math.Abs(got-tc.want) > 0.01 {
			t.Errorf("%s: rise = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestSubSupOffsets(t *testing.T) {
	// The offsets are relative to the (reduced) font size of the element.
	fs := 20 * 0.83
	if got := vaRise(t, `<p style="font-size: 20pt">Plain<sup>Sup</sup></p>`, "Plain", "Sup"); math.Abs(got-0.35*fs) > 0.01 {
		t.Errorf("sup rise = %v, want %v", got, 0.35*fs)
	}
	if got := vaRise(t, `<p style="font-size: 20pt">Plain<sub>Sub</sub></p>`, "Plain", "Sub"); math.Abs(got+0.2*fs) > 0.01 {
		t.Errorf("sub rise = %v, want %v", got, -0.2*fs)
	}
}

func TestSupAuthorOverride(t *testing.T) {
	html := `<style>sup { vertical-align: baseline }</style><p style="font-size: 20pt">Plain<sup>Sup</sup></p>`
	if got := vaRise(t, html, "Plain", "Sup"); math.Abs(got) > 0.01 {
		t.Errorf("sup with vertical-align: baseline rose by %v", got)
	}
}

func TestVerticalAlignParentRelative(t *testing.T) {
	const small = `font-size: 10pt;`
	// text-top: the small box's top meets the parent font's top, so it is raised.
	if got := vaRise(t, `<p style="font-size: 20pt">Plain<span style="`+small+`vertical-align: text-top">Target</span></p>`, "Plain", "Target"); got <= 0.1 {
		t.Errorf("text-top rise = %v, want > 0", got)
	}
	// text-bottom: the small box's bottom meets the parent font's bottom, so it is lowered.
	if got := vaRise(t, `<p style="font-size: 20pt">Plain<span style="`+small+`vertical-align: text-bottom">Target</span></p>`, "Plain", "Target"); got >= -0.1 {
		t.Errorf("text-bottom rise = %v, want < 0", got)
	}
	// middle: differs from the baseline position.
	if got := vaRise(t, `<p style="font-size: 20pt">Plain<span style="`+small+`vertical-align: middle">Target</span></p>`, "Plain", "Target"); math.Abs(got) <= 0.1 {
		t.Errorf("middle rise = %v, want non-zero", got)
	}
}

func TestVerticalAlignTopBottom(t *testing.T) {
	// The tall run sets the line box; a small top/bottom run is moved to
	// the line box's top/bottom edge.
	const tall = `<span style="font-size: 30pt">Big</span>`
	top := vaRise(t, `<p>`+tall+`<span style="font-size: 10pt; vertical-align: top">Target</span></p>`, "Big", "Target")
	if top <= 0.1 {
		t.Errorf("top rise = %v, want > 0", top)
	}
	bottom := vaRise(t, `<p>`+tall+`<span style="font-size: 10pt; vertical-align: bottom">Target</span></p>`, "Big", "Target")
	if bottom >= -0.1 {
		t.Errorf("bottom rise = %v, want < 0", bottom)
	}
}

func TestRubyVerticalAlignSingleShift(t *testing.T) {
	// The ruby's own shift must apply once, not once on the ruby cell
	// and again on its base cells: super at 20pt raises the base by 7pt.
	items := textItems(layoutTable(t, `<p style="font-size: 20pt">Plain<ruby style="vertical-align: super">漢字<rt>かんじ</rt></ruby></p>`, Options{}))
	plain := findItemText(t, items, "Plain")
	base := findItemText(t, items, "漢字")
	if got := plain.Y - base.Y; math.Abs(got-7) > 0.6 {
		t.Errorf("ruby base rise = %v, want about 7 (single super shift)", got)
	}
}

func TestImageVerticalAlignMiddle(t *testing.T) {
	// A 40x40px image is a 30pt box. middle puts its midpoint half an
	// x-height (0.25 * 20pt parent font) above the baseline, so the
	// image sits 0.25*20 - 30/2 = -10pt relative to a baseline image:
	// its top edge is 10pt lower.
	uri := testPNGDataURI(t, 40, 40)
	yOf := func(style string) float64 {
		page := run(t, `<body><p style="font-size: 20pt">x <img src="`+uri+`" style="`+style+`"></p></body>`)
		items := imageItems(page)
		if len(items) != 1 {
			t.Fatalf("got %d image items, want 1", len(items))
		}
		return items[0].Y - textItems(page)[0].Y
	}
	if got := yOf("vertical-align: middle") - yOf(""); math.Abs(got-10) > 0.01 {
		t.Errorf("middle image top moved by %v, want +10 (lowered)", got)
	}
	// text-top aligns the image top with the parent font's top. The
	// image (30pt) is taller than the parent ascent, so its top edge
	// moves down from the baseline placement.
	if got := yOf("vertical-align: text-top") - yOf(""); got <= 0.1 {
		t.Errorf("text-top image top moved by %v, want > 0 (lowered to the parent top)", got)
	}
}

func TestMiddleAlignedTallImageDoesNotAddSpaceAbove(t *testing.T) {
	uri := testPNGDataURI(t, 40, 160)
	pages := run(t, `<body style="margin:0"><div style="line-height:0"><img src="`+uri+`" style="vertical-align:middle"></div></body>`)
	images := imageItems(pages)
	if len(images) != 1 {
		t.Fatalf("got %d images, want 1", len(images))
	}
	if images[0].Y > 0.1 {
		t.Errorf("image top = %v, want no extra space above", images[0].Y)
	}
}
