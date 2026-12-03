package layout

import (
	"math"
	"strings"
	"testing"
)

func gradItems(pages []*Page) []GradientItem {
	var out []GradientItem
	for _, p := range pages {
		for _, it := range p.Items {
			if g, ok := it.(GradientItem); ok {
				out = append(out, g)
			}
		}
	}
	return out
}

func oneGradient(t *testing.T, style string) GradientItem {
	t.Helper()
	pages := run(t, `<body style="margin:0"><div style="`+style+`"></div></body>`)
	got := gradItems(pages)
	if len(got) != 1 {
		t.Fatalf("%s: %d gradient items, want 1", style, len(got))
	}
	return got[0]
}

func TestGradientHorizontal(t *testing.T) {
	// The padding box is 100×40 pt: width plus padding-top, with a 5pt border.
	g := oneGradient(t, "width:100pt;padding-top:40pt;border:5pt solid black;background-image:linear-gradient(to right, red, blue)")
	if !bgNear(g.W, 110) || !bgNear(g.H, 50) {
		t.Errorf("clip = %v×%v, want the 110×50 border box", g.W, g.H)
	}
	if !bgNear(g.GradW, 100) || !bgNear(g.GradH, 40) || !bgNear(g.GradX, g.X+5) || !bgNear(g.GradY, g.Y+5) {
		t.Errorf("gradient area = %+v", g)
	}
	if !bgNear(g.VX, 1) || !bgNear(g.VY, 0) || !bgNear(g.LineLen, 100) {
		t.Errorf("direction = (%v, %v) length %v, want (1, 0) 100", g.VX, g.VY, g.LineLen)
	}
	if len(g.Stops) != 2 || g.Stops[0].Pos != 0 || g.Stops[1].Pos != 1 {
		t.Fatalf("stops = %+v", g.Stops)
	}
	if g.Stops[0].Color.R != 1 || g.Stops[1].Color.B != 1 {
		t.Errorf("stop colors = %+v", g.Stops)
	}
	// Left edge, center and right edge of the area.
	if f := g.Frac(g.GradX, g.GradY); !bgNear(f, 0) {
		t.Errorf("left frac = %v", f)
	}
	if f := g.Frac(g.GradX+50, g.GradY+20); !bgNear(f, 0.5) {
		t.Errorf("center frac = %v", f)
	}
	if f := g.Frac(g.GradX+100, g.GradY+40); !bgNear(f, 1) {
		t.Errorf("right frac = %v", f)
	}
}

func TestGradientDefaultAndAngles(t *testing.T) {
	g := oneGradient(t, "width:100pt;padding-top:50pt;background:linear-gradient(red, blue)")
	if !bgNear(g.VX, 0) || !bgNear(g.VY, 1) || !bgNear(g.LineLen, 50) {
		t.Errorf("default direction = (%v, %v) length %v, want (0, 1) 50", g.VX, g.VY, g.LineLen)
	}
	// 45deg on a 100×50 box: v = (√½, -√½), L = (100+50)·√½.
	g = oneGradient(t, "width:100pt;padding-top:50pt;background:linear-gradient(45deg, red, blue)")
	s := math.Sqrt(0.5)
	if !bgNear(g.VX, s) || !bgNear(g.VY, -s) || !bgNear(g.LineLen, 150*s) {
		t.Errorf("45deg direction = (%v, %v) length %v", g.VX, g.VY, g.LineLen)
	}
}

func TestGradientCorner(t *testing.T) {
	// "to top right" on 200×100: the corners sit exactly at 0 (bottom-left)
	// and 1 (top-right), and the direction is perpendicular to the diagonal
	// from the top-left to the bottom-right corner.
	g := oneGradient(t, "width:200pt;padding-top:100pt;background:linear-gradient(to top right, red, blue)")
	if f := g.Frac(g.GradX, g.GradY+100); !bgNear(f, 0) {
		t.Errorf("bottom-left frac = %v, want 0", f)
	}
	if f := g.Frac(g.GradX+200, g.GradY); !bgNear(f, 1) {
		t.Errorf("top-right frac = %v, want 1", f)
	}
	if f := g.Frac(g.GradX, g.GradY); !bgNear(f, 0.5) {
		t.Errorf("top-left frac = %v, want 0.5", f)
	}
	if f := g.Frac(g.GradX+200, g.GradY+100); !bgNear(f, 0.5) {
		t.Errorf("bottom-right frac = %v, want 0.5", f)
	}
}

func TestGradientStopResolution(t *testing.T) {
	pos := func(style string) []float64 {
		t.Helper()
		g := oneGradient(t, "width:200pt;padding-top:10pt;background:"+style)
		var out []float64
		for _, s := range g.Stops {
			out = append(out, s.Pos)
		}
		return out
	}
	same := func(name string, got, want []float64) {
		t.Helper()
		if len(got) != len(want) {
			t.Errorf("%s: %v, want %v", name, got, want)
			return
		}
		for i := range got {
			if !bgNear(got[i], want[i]) {
				t.Errorf("%s: %v, want %v", name, got, want)
				return
			}
		}
	}
	same("even", pos("linear-gradient(to right, red, yellow, lime, blue)"), []float64{0, 1.0 / 3, 2.0 / 3, 1})
	same("between", pos("linear-gradient(to right, red 20%, yellow, lime, blue 80%)"), []float64{0.2, 0.4, 0.6, 0.8})
	same("ends", pos("linear-gradient(to right, red 10%, blue 60%)"), []float64{0.1, 0.6})
	same("middle only", pos("linear-gradient(to right, red, yellow 25%, blue)"), []float64{0, 0.25, 1})
	// A stop before its predecessor is clamped up to it.
	same("monotonic", pos("linear-gradient(to right, red 60%, yellow 30%, blue)"), []float64{0.6, 0.6, 1})
	// The clamp happens before unpositioned stops are spread, so the
	// lime between the clamped yellow (60%) and blue (100%) lands at 80%.
	same("clamp before spread", pos("linear-gradient(to right, red 60%, yellow 30%, lime, blue)"), []float64{0.6, 0.6, 0.8, 1})
	// Lengths are divided by the gradient line length (200pt).
	same("length", pos("linear-gradient(to right, red 50pt, blue 150pt)"), []float64{0.25, 0.75})
	same("px", pos("linear-gradient(to right, red 0, blue 200px)"), []float64{0, 200 * 0.75 / 200})
}

func TestGradientNone(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="width:100pt;padding-top:40pt;background-image:linear-gradient(red, blue);background-image:none"></div></body>`)
	if got := gradItems(pages); len(got) != 0 {
		t.Errorf("%d gradient items for background-image:none", len(got))
	}
}

func TestGradientSplitAcrossPages(t *testing.T) {
	// A single unbreakable box taller than a page stays on one page, so
	// the tall box is made with flowing text content: the div's box then
	// spans pages and its background must split with it.
	content := strings.Repeat("line<br>", 120)
	pages := run(t, `<body style="margin:0"><div style="background:linear-gradient(red, blue)">`+content+`</div></body>`)
	got := gradItems(pages)
	if len(got) < 2 {
		t.Fatalf("%d gradient items, want at least 2 pages", len(got))
	}
	gradH := got[0].GradH
	if gradH <= 841 {
		t.Fatalf("GradH = %v, want a multi-page height", gradH)
	}
	// Every fragment shares the gradient area's size, shifted by the page
	// offset so it stays one continuous gradient; the clips are slices.
	var clipH float64
	for i, g := range got {
		if !bgNear(g.GradH, gradH) {
			t.Errorf("fragment %d: GradH = %v, want %v", i, g.GradH, gradH)
		}
		if g.H >= gradH {
			t.Errorf("fragment %d: clip H = %v is not a slice", i, g.H)
		}
		clipH += g.H
	}
	if !bgNear(clipH, gradH) {
		t.Errorf("clip heights sum to %v, want %v", clipH, gradH)
	}
	// Each clip sits at its own offset into the gradient area: the second
	// fragment starts where the first one ended.
	if !bgNear(got[0].Y-got[0].GradY, 0) || !bgNear(got[1].Y-got[1].GradY, got[0].H) {
		t.Errorf("clip offsets into the gradient = %v, %v; first clip H = %v",
			got[0].Y-got[0].GradY, got[1].Y-got[1].GradY, got[0].H)
	}
}

func TestRadialGradientGeometry(t *testing.T) {
	// A 100×50 area. The default is ellipse farthest-corner at the center,
	// so the corners sit exactly at fraction 1.
	g := oneGradient(t, "width:100pt;padding-top:50pt;background-image:radial-gradient(red, blue)")
	if g.Kind != 1 {
		t.Fatalf("Kind = %d, want radial (1)", g.Kind)
	}
	if f := g.Frac(g.GradX+50, g.GradY+25); !bgNear(f, 0) {
		t.Errorf("center frac = %v, want 0", f)
	}
	if f := g.Frac(g.GradX+100, g.GradY+50); !bgNear(f, 1) {
		t.Errorf("corner frac = %v, want 1", f)
	}
	if f := g.Frac(g.GradX, g.GradY); !bgNear(f, 1) {
		t.Errorf("opposite corner frac = %v, want 1", f)
	}
	// The ellipse keeps the box's aspect ratio: halfway along the width is
	// the same fraction as halfway along the height.
	if a, b := g.Frac(g.GradX+75, g.GradY+25), g.Frac(g.GradX+50, g.GradY+37.5); !bgNear(a, b) {
		t.Errorf("ellipse fractions differ: %v vs %v", a, b)
	}
	// circle closest-side: radius is the distance to the nearest side (25).
	g = oneGradient(t, "width:100pt;padding-top:50pt;background:radial-gradient(circle closest-side, red, blue)")
	if f := g.Frac(g.GradX+75, g.GradY+25); !bgNear(f, 1) {
		t.Errorf("closest-side frac at r=25 = %v, want 1", f)
	}
	if f := g.Frac(g.GradX+50, g.GradY+25+12.5); !bgNear(f, 0.5) {
		t.Errorf("closest-side frac at r=12.5 = %v, want 0.5", f)
	}
	// An explicit circle radius and center.
	g = oneGradient(t, "width:100pt;padding-top:50pt;background:radial-gradient(circle 20pt at 10pt 10pt, red, blue)")
	if f := g.Frac(g.GradX+30, g.GradY+10); !bgNear(f, 1) {
		t.Errorf("explicit radius frac = %v, want 1", f)
	}
	if f := g.Frac(g.GradX+10, g.GradY+10); !bgNear(f, 0) {
		t.Errorf("explicit center frac = %v, want 0", f)
	}
	// Bitmap renders without panicking and paints the center with the
	// first stop and the far corner with the last.
	img := g.Bitmap(1, 256)
	if img == nil {
		t.Fatal("nil bitmap")
	}
	if c := img.NRGBAAt(10, 10); c.R < 240 {
		t.Errorf("center pixel = %+v, want about red", c)
	}
	if c := img.NRGBAAt(99, 49); c.B != 255 {
		t.Errorf("far pixel = %+v, want blue", c)
	}
}

func TestConicGradientGeometry(t *testing.T) {
	g := oneGradient(t, "width:100pt;padding-top:100pt;background-image:conic-gradient(red, blue)")
	if g.Kind != 2 {
		t.Fatalf("Kind = %d, want conic (2)", g.Kind)
	}
	cx, cy := g.GradX+50, g.GradY+50
	for _, tt := range []struct {
		name string
		x, y float64
		want float64
	}{
		{"top", cx, cy - 50, 0},
		{"right", cx + 50, cy, 0.25},
		{"bottom", cx, cy + 50, 0.5},
		{"left", cx - 50, cy, 0.75},
	} {
		if f := g.Frac(tt.x, tt.y); !bgNear(f, tt.want) {
			t.Errorf("%s frac = %v, want %v", tt.name, f, tt.want)
		}
	}
	// "from 90deg" rotates the start to the right.
	g = oneGradient(t, "width:100pt;padding-top:100pt;background-image:conic-gradient(from 90deg, red, blue)")
	cx, cy = g.GradX+50, g.GradY+50
	// The angle sits on the wrap-around, so accept either side of it.
	if f := g.Frac(cx+50, cy); !bgNear(f, 0) && !bgNear(f, 1) {
		t.Errorf("from 90deg: right frac = %v, want 0", f)
	}
	if f := g.Frac(cx, cy-50); !bgNear(f, 0.75) {
		t.Errorf("from 90deg: top frac = %v, want 0.75", f)
	}
	// A custom center moves the origin of the angles.
	g = oneGradient(t, "width:100pt;padding-top:100pt;background-image:conic-gradient(at 0% 0%, red, blue)")
	if f := g.Frac(g.GradX+50, g.GradY); !bgNear(f, 0.25) {
		t.Errorf("at 0%% 0%%: point right of the center frac = %v, want 0.25", f)
	}
}

func TestRepeatingGradient(t *testing.T) {
	// The stops span 0..20pt of a 100pt line, so the pattern repeats every
	// 20% and fraction 0.25 looks like fraction 0.05.
	g := oneGradient(t, "width:100pt;padding-top:10pt;background:repeating-linear-gradient(to right, red 0, blue 20pt)")
	if !g.Repeat {
		t.Fatal("Repeat not set")
	}
	if a, b := g.ColorAt(0.25), g.ColorAt(0.05); a != b {
		t.Errorf("ColorAt(0.25) = %+v, ColorAt(0.05) = %+v, want equal", a, b)
	}
	if a, b := g.ColorAt(-0.15), g.ColorAt(0.05); a != b {
		t.Errorf("ColorAt(-0.15) = %+v, ColorAt(0.05) = %+v, want equal", a, b)
	}
	// A non-repeating gradient holds the last color instead.
	g = oneGradient(t, "width:100pt;padding-top:10pt;background:linear-gradient(to right, red 0, blue 20pt)")
	if c := g.ColorAt(0.9); c.B != 255 {
		t.Errorf("non-repeating ColorAt(0.9) = %+v, want blue", c)
	}
}

func TestRepeatingGradientZeroPeriod(t *testing.T) {
	// Both stops sit at 10pt of a 100pt line: the repeat period is zero,
	// so CSS Images renders the gradient as a solid image of its average
	// color — for two stops, the plain mean (purple for red and blue).
	g := oneGradient(t, "width:100pt;padding-top:10pt;background:repeating-linear-gradient(to right, red 10pt, blue 10pt)")
	if !g.Repeat {
		t.Fatal("Repeat not set")
	}
	for _, f := range []float64{-1, 0, 0.05, 0.1, 0.5, 2} {
		if c := g.ColorAt(f); c.R != 128 || c.G != 0 || c.B != 128 || c.A != 255 {
			t.Errorf("zero-period ColorAt(%v) = %+v, want solid (128, 0, 128)", f, c)
		}
	}
	// Three stops re-space equally, so the middle stop weighs twice the
	// end stops: red/white/blue averages to (0.75, 0.5, 0.75), the
	// example worked in CSS Images.
	g = oneGradient(t, "width:100pt;padding-top:10pt;background:repeating-linear-gradient(to right, red 10pt, white 10pt, blue 10pt)")
	if c := g.ColorAt(0.3); c.R != 191 || c.G != 128 || c.B != 191 {
		t.Errorf("zero-period three-stop ColorAt = %+v, want (191, 128, 191)", c)
	}
}

func TestGradientColorAt(t *testing.T) {
	g := oneGradient(t, "width:100pt;padding-top:10pt;background:linear-gradient(to right, red, blue 50%, lime)")
	mid := g.ColorAt(0.25)
	if mid.R < 126 || mid.R > 129 || mid.B < 126 || mid.B > 129 || mid.A != 255 {
		t.Errorf("ColorAt(0.25) = %+v, want about (128, 0, 128)", mid)
	}
	if c := g.ColorAt(-1); c.R != 255 {
		t.Errorf("before the first stop = %+v, want red", c)
	}
	if c := g.ColorAt(2); c.G != 255 {
		t.Errorf("after the last stop = %+v, want lime", c)
	}
}
