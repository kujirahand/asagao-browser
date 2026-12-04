package layout

import (
	"math"
	"testing"
)

// Issue #155: a specified height sets the content-box height of a
// regular block, so an empty element with a width, a height and a
// background paints its rectangle instead of collapsing to zero.
func TestBlockHeightEmptyElementBackground(t *testing.T) {
	pages := run(t, `<body style="margin:0"><h1>title</h1><div style="background:#3366cc;width:200px;height:80px"></div><p>para</p></body>`)
	fill, _ := rectItems(pages[0])
	if fill == nil {
		t.Fatal("empty sized div emitted no background rect")
	}
	if math.Abs(fill.W-200*0.75) > 0.01 || math.Abs(fill.H-80*0.75) > 0.01 {
		t.Errorf("rect = %v x %v pt, want %v x %v (200px x 80px)", fill.W, fill.H, 200*0.75, 80*0.75)
	}
	if fill.Fill == nil || math.Abs(fill.Fill.R-0x33/255.0) > 0.01 || math.Abs(fill.Fill.G-0x66/255.0) > 0.01 || math.Abs(fill.Fill.B-0xcc/255.0) > 0.01 {
		t.Errorf("fill color = %v, want #3366cc", fill.Fill)
	}
}

// The height sets the box height exactly: padding and border add on
// top of the content-box height, and content taller than the height
// overflows without growing the box (Issue #380).
func TestBlockHeightCapsBox(t *testing.T) {
	// Content (one line) is shorter than 80px: the box is 80px plus
	// padding and border.
	pages := run(t, `<body style="margin:0"><div style="background:#f00;height:80px;padding:10px;border:5px solid #000">x</div></body>`)
	fill, _ := rectItems(pages[0])
	if fill == nil {
		t.Fatal("no background rect")
	}
	want := (80 + 20 + 10) * 0.75
	if math.Abs(fill.H-want) > 0.01 {
		t.Errorf("box height = %v pt, want %v (height + padding + border)", fill.H, want)
	}
	// A height below the content height caps the box at the height:
	// the background rect is 1px tall while the auto box wraps the
	// whole line.
	small := run(t, `<body style="margin:0"><div style="background:#f00;height:1px">x</div></body>`)
	auto := run(t, `<body style="margin:0"><div style="background:#f00">x</div></body>`)
	fs, _ := rectItems(small[0])
	fa, _ := rectItems(auto[0])
	if fs == nil || fa == nil {
		t.Fatal("no background rect")
	}
	if math.Abs(fs.H-1*0.75) > 0.01 {
		t.Errorf("height:1px box = %v pt, want %v (1px)", fs.H, 1*0.75)
	}
	if fa.H <= fs.H {
		t.Errorf("auto box = %v pt, want taller than the capped box %v pt", fa.H, fs.H)
	}
}

// Issue #380: height:0 counts. The image-replacement shape —
// height:0 plus padding-top plus a background over tall content —
// gives a box of just the padding, and following content starts
// right below it instead of below the hidden content.
func TestBlockHeightZeroImageReplacement(t *testing.T) {
	src := `<body style="margin:0"><div style="background:#f00;height:0;padding-top:16px">one<br>two<br>three<br>four<br>five</div><p>para</p></body>`
	pages := run(t, src)
	fill, _ := rectItems(pages[0])
	if fill == nil {
		t.Fatal("no background rect")
	}
	if math.Abs(fill.H-16*0.75) > 0.01 {
		t.Errorf("box height = %v pt, want %v (padding-top only)", fill.H, 16*0.75)
	}
	// The paragraph must sit exactly where it sits after an EMPTY
	// box of the same shape: the five overflowing lines inside the
	// capped box do not push it down at all.
	paraY := func(src string) float64 {
		for _, it := range run(t, src)[0].Items {
			if ti, ok := it.(TextItem); ok && ti.Text == "para" {
				return ti.Y
			}
		}
		t.Fatal("para text not found")
		return 0
	}
	got := paraY(src)
	empty := paraY(`<body style="margin:0"><div style="background:#f00;height:0;padding-top:16px"></div><p>para</p></body>`)
	if math.Abs(got-empty) > 0.01 {
		t.Errorf("para at y=%v pt, want %v (same as after the empty box)", got, empty)
	}
}

// The space the height reserves also pushes following content down,
// and a percentage height (whose containing block height is unknown)
// behaves as auto.
func TestBlockHeightPushesFollowingContent(t *testing.T) {
	yOf := func(src string) float64 {
		pages := run(t, src)
		for _, it := range pages[0].Items {
			if ti, ok := it.(TextItem); ok && ti.Text == "para" {
				return ti.Y
			}
		}
		t.Fatal("para text not found")
		return 0
	}
	withH := yOf(`<body style="margin:0"><div style="height:80px"></div><p>para</p></body>`)
	auto := yOf(`<body style="margin:0"><div></div><p>para</p></body>`)
	if math.Abs((withH-auto)-80*0.75) > 0.5 {
		t.Errorf("height:80px pushed para by %v pt, want %v", withH-auto, 80*0.75)
	}
	pct := yOf(`<body style="margin:0"><div style="height:50%"></div><p>para</p></body>`)
	if math.Abs(pct-auto) > 0.5 {
		t.Errorf("height:50%% para at %v, auto at %v, want equal (percent = auto)", pct, auto)
	}
}
