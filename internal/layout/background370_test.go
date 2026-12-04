package layout

import (
	"strings"
	"testing"
)

// Issue #370 stage 3: background-clip / background-origin geometry and
// <colgroup> / <col> background colors.

func TestBgClipColorRect(t *testing.T) {
	// Border box is 140x40 (100 content + 2*10 padding + 2*10 border;
	// height is padding+border only, the div is empty).
	base := `<body style="margin:0"><div style="width:100pt;padding:10pt;border:10pt solid #000;background-color:#ff0000;` + "%s" + `"></div></body>`
	cases := []struct {
		decl       string
		x, y, w, h float64
	}{
		{"", 0, 0, 140, 40},
		{"background-clip: padding-box", 10, 10, 120, 20},
		{"background-clip: content-box", 20, 20, 100, 0.001}, // h checked as >= 0 below
		{"background: content-box #ff0000", 20, 20, 100, 0.001},
	}
	for _, c := range cases {
		pages := run(t, strings.Replace(base, "%s", c.decl, 1))
		fs := fills(pages)
		if c.decl == "background-clip: content-box" || strings.HasPrefix(c.decl, "background:") {
			// Content height is 0, so no fill is painted at all.
			if len(fs) != 0 {
				t.Errorf("%s: %d fills, want 0 (zero-height content box)", c.decl, len(fs))
			}
			continue
		}
		if len(fs) != 1 {
			t.Fatalf("%s: %d fills, want 1", c.decl, len(fs))
		}
		f := fs[0]
		if !bgNear(f.X, c.x) || !bgNear(f.Y, c.y) || !bgNear(f.W, c.w) || !bgNear(f.H, c.h) {
			t.Errorf("%s: fill = (%v,%v %vx%v), want (%v,%v %vx%v)", c.decl, f.X, f.Y, f.W, f.H, c.x, c.y, c.w, c.h)
		}
	}
}

func TestBgClipContentBoxWithContent(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="width:100pt;padding:10pt;border:10pt solid #000;background-color:#ff0000;background-clip: content-box">x</div></body>`)
	fs := fills(pages)
	if len(fs) != 1 {
		t.Fatalf("%d fills, want 1", len(fs))
	}
	f := fs[0]
	if !bgNear(f.X, 20) || !bgNear(f.Y, 20) || !bgNear(f.W, 100) || !(f.H > 0) {
		t.Errorf("content-box fill = (%v,%v %vx%v), want x=20 y=20 w=100 h>0", f.X, f.Y, f.W, f.H)
	}
}

func TestBgClipRadiiAsymmetric(t *testing.T) {
	// Asymmetric borders: left 4pt, right 20pt. The border box is
	// 124x30, so boxRadii first scales the uniform 30pt radius to
	// 15 (the height fit). A padding-box clip then shrinks the left
	// corners by 4 (to 11) and the right corners by 20 (to 0):
	// per-corner insets, not one inset for all (Sol review, stage 3).
	pages := run(t, `<body style="margin:0"><div style="width:100pt;padding-top:30pt;border:solid #000;border-width:0 20pt 0 4pt;border-radius:30pt;background-color:#ff0000;background-clip:padding-box"></div></body>`)
	fs := fills(pages)
	if len(fs) != 1 {
		t.Fatalf("%d fills, want 1", len(fs))
	}
	f := fs[0]
	wantX := [4]float64{11, 0, 0, 11} // TL, TR, BR, BL
	for i := 0; i < 4; i++ {
		if !bgNear(f.RadiusX[i], wantX[i]) {
			t.Errorf("RadiusX[%d] = %v, want %v (all: %v)", i, f.RadiusX[i], wantX[i], f.RadiusX)
		}
	}
}

func TestBgOriginImageAndGradient(t *testing.T) {
	uri := solidDataURI(t, 40, 20, "png")
	box := func(style string) BackgroundImageItem {
		t.Helper()
		pages := run(t, `<body style="margin:0"><div style="width:100pt;padding:10pt;border:10pt solid #000;`+style+`"></div></body>`)
		got := bgItems(pages)
		if len(got) != 1 {
			t.Fatalf("%s: %d background images, want 1", style, len(got))
		}
		return got[0]
	}
	// Default origin is the padding box: origin at (10,10), clip is
	// the border box.
	img := box("background-image:url(" + uri + ");background-repeat:no-repeat")
	if !bgNear(img.OriginX, 10) || !bgNear(img.X, 0) || !bgNear(img.W, 140) {
		t.Errorf("default: originX=%v clip=(%v w=%v), want 10 / 0,140", img.OriginX, img.X, img.W)
	}
	// content-box origin moves the tile origin to (20,20).
	img = box("background-image:url(" + uri + ");background-repeat:no-repeat;background-origin:content-box")
	if !bgNear(img.OriginX, 20) || !bgNear(img.OriginY, 20) {
		t.Errorf("content origin: origin=(%v,%v), want 20,20", img.OriginX, img.OriginY)
	}
	// padding-box clip shrinks the clip rect, origin stays padding.
	img = box("background-image:url(" + uri + ");background-repeat:no-repeat;background-clip:padding-box")
	if !bgNear(img.X, 10) || !bgNear(img.W, 120) || !bgNear(img.OriginX, 10) {
		t.Errorf("padding clip: clip=(%v w=%v) originX=%v, want 10,120 / 10", img.X, img.W, img.OriginX)
	}
	// Gradients follow the same origin/clip boxes.
	pages := run(t, `<body style="margin:0"><div style="width:100pt;padding:10pt;border:10pt solid #000;background-image:linear-gradient(#ff0000,#0000ff);background-origin:content-box;background-clip:padding-box">x</div></body>`)
	var grad *GradientItem
	for _, p := range pages {
		for _, it := range p.Items {
			if g, ok := it.(GradientItem); ok {
				gg := g
				grad = &gg
			}
		}
	}
	if grad == nil {
		t.Fatal("no gradient item")
	}
	if !bgNear(grad.GradX, 20) || !bgNear(grad.GradW, 100) || !bgNear(grad.X, 10) || !bgNear(grad.W, 120) {
		t.Errorf("gradient: grad=(%v w=%v) clip=(%v w=%v), want 20,100 / 10,120", grad.GradX, grad.GradW, grad.X, grad.W)
	}
}

func findFill(fs []RectItem, r, g, b float64) int {
	for i, f := range fs {
		if f.Fill != nil && bgNear(f.Fill.R, r) && bgNear(f.Fill.G, g) && bgNear(f.Fill.B, b) {
			return i
		}
	}
	return -1
}

func TestColBackgrounds(t *testing.T) {
	pages := layoutTable(t, `<table><colgroup><col style="background-color:#ff0000"><col style="background-color:#00ff00"></colgroup><tr><td>A</td><td>B</td></tr></table>`, Options{})
	fs := fills(pages)
	ri, gi := findFill(fs, 1, 0, 0), findFill(fs, 0, 1, 0)
	if ri < 0 || gi < 0 {
		t.Fatalf("col fills missing: red=%d green=%d of %d fills", ri, gi, len(fs))
	}
	if !(fs[ri].X < fs[gi].X) || !bgNear(fs[ri].Y, fs[gi].Y) || !bgNear(fs[ri].H, fs[gi].H) {
		t.Errorf("col fills geometry: red=(%v,%v %vx%v) green=(%v,%v %vx%v)", fs[ri].X, fs[ri].Y, fs[ri].W, fs[ri].H, fs[gi].X, fs[gi].Y, fs[gi].W, fs[gi].H)
	}
}

func TestColGroupUnderColAndCellOver(t *testing.T) {
	// colgroup yellow, col red, second cell blue: paint order must be
	// group < col < cell.
	pages := layoutTable(t, `<table><colgroup style="background-color:#ffff00"><col style="background-color:#ff0000"><col></colgroup><tr><td>A</td><td style="background-color:#0000ff">B</td></tr></table>`, Options{})
	fs := fills(pages)
	yi, ri, bi := findFill(fs, 1, 1, 0), findFill(fs, 1, 0, 0), findFill(fs, 0, 0, 1)
	if yi < 0 || ri < 0 || bi < 0 {
		t.Fatalf("fills missing: yellow=%d red=%d blue=%d", yi, ri, bi)
	}
	if !(yi < ri && ri < bi) {
		t.Errorf("paint order yellow=%d red=%d blue=%d, want group < col < cell", yi, ri, bi)
	}
	// The group layer is painted per column segment: one yellow fill
	// under the red col, and one more under the second column.
	yellows := 0
	for _, f := range fs {
		if f.Fill != nil && bgNear(f.Fill.R, 1) && bgNear(f.Fill.G, 1) && bgNear(f.Fill.B, 0) {
			yellows++
		}
	}
	if yellows != 2 {
		t.Errorf("%d yellow group fills, want 2 (one per column)", yellows)
	}
	if !bgNear(fs[yi].W, fs[ri].W) {
		t.Errorf("group and col fills of column 0 differ in width: %v vs %v", fs[yi].W, fs[ri].W)
	}
}

func TestColGroupSpanBackground(t *testing.T) {
	pages := layoutTable(t, `<table><colgroup span="2" style="background-color:#ff0000"></colgroup><tr><td>A</td><td>B</td></tr></table>`, Options{})
	fs := fills(pages)
	n := 0
	for _, f := range fs {
		if f.Fill != nil && bgNear(f.Fill.R, 1) && bgNear(f.Fill.G, 0) {
			n++
		}
	}
	if n != 2 {
		t.Errorf("span=2 colgroup produced %d red fills, want 2 (one per column)", n)
	}
}

func TestColBackgroundRepeatsWithThead(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<table><colgroup><col style="background-color:#ff0000"></colgroup><thead><tr><th>H</th></tr></thead><tbody>`)
	for i := 0; i < 80; i++ {
		sb.WriteString(`<tr><td>row</td></tr>`)
	}
	sb.WriteString(`</tbody></table>`)
	pages := layoutTable(t, sb.String(), Options{})
	if len(pages) < 2 {
		t.Fatalf("%d pages, want at least 2", len(pages))
	}
	for pi, p := range pages {
		found := false
		for _, it := range p.Items {
			if r, ok := it.(RectItem); ok && r.Fill != nil && bgNear(r.Fill.R, 1) && bgNear(r.Fill.G, 0) && bgNear(r.Fill.B, 0) {
				found = true
			}
		}
		if !found {
			t.Errorf("page %d has no red column fill", pi+1)
		}
	}
}
