package layout

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

func shadowFills(pages []*Page, r, g, b float64) []RectItem {
	var out []RectItem
	for _, f := range fills(pages) {
		if f.Fill != nil && f.Fill.R == r && f.Fill.G == g && f.Fill.B == b {
			out = append(out, f)
		}
	}
	return out
}

func TestBoxShadowBlockGeometry(t *testing.T) {
	// 100x50 px box at the origin; shadow offset 10px/5px, spread 2px.
	// In points: box 75x37.5, offset (7.5, 3.75), spread 1.5.
	pages := layoutSrc(t, `<body style="margin:0"><div style="width:100px;height:50px;box-shadow:10px 5px 0 2px rgb(255,0,0)"></div></body>`, Options{})
	got := shadowFills(pages, 1, 0, 0)
	if len(got) != 1 {
		t.Fatalf("shadow fills = %+v, want 1", got)
	}
	f := got[0]
	if !bgNear(f.X, 6) || !bgNear(f.Y, 2.25) || !bgNear(f.W, 78) || !bgNear(f.H, 40.5) {
		t.Errorf("shadow rect = (%v, %v, %v, %v), want (6, 2.25, 78, 40.5)", f.X, f.Y, f.W, f.H)
	}
}

func TestBoxShadowDoesNotFillTransparentBox(t *testing.T) {
	pages := layoutSrc(t, `<body style="margin:0"><div style="width:100px;height:50px;box-shadow:0 1px red"></div></body>`, Options{})
	got := shadowFills(pages, 1, 0, 0)
	if len(got) != 1 || !bgNear(got[0].Y, 37.5) || !bgNear(got[0].H, 0.75) {
		t.Fatalf("shadow = %+v, want only a 1px strip below the box", got)
	}
}

func TestBoxShadowBlurLayers(t *testing.T) {
	pages := layoutSrc(t, `<body style="margin:0"><div style="width:40px;height:40px;box-shadow:0 0 8px 0 rgba(0,0,255,0.5)"></div></body>`, Options{})
	got := shadowFills(pages, 0, 0, 1)
	if len(got) != 3 {
		t.Fatalf("blur layers = %d, want 3", len(got))
	}
	// Outermost first: 30pt box expanded by the full 6pt blur.
	if !bgNear(got[0].W, 42) || !bgNear(got[0].Fill.A, 0.15) {
		t.Errorf("outer layer = %+v, want W 42 and A 0.15", got[0])
	}
	if !bgNear(got[2].W, 34) || !bgNear(got[2].Fill.A, 0.4) {
		t.Errorf("inner layer = %+v, want W 34 and A 0.4", got[2])
	}
}

func TestBoxShadowInsetStroke(t *testing.T) {
	pages := layoutSrc(t, `<body style="margin:0"><div style="width:40px;height:40px;box-shadow:inset 0 0 0 4px rgb(0,200,0)"></div></body>`, Options{})
	var strokes []RectItem
	for _, p := range pages {
		for _, it := range p.Items {
			if r, ok := it.(RectItem); ok && r.Stroke != nil {
				strokes = append(strokes, r)
			}
		}
	}
	if len(strokes) != 1 {
		t.Fatalf("inset strokes = %+v, want 1", strokes)
	}
	// 4px = 3pt ring inside the 30pt box: centerline inset by 1.5pt.
	s := strokes[0]
	if !bgNear(s.X, 1.5) || !bgNear(s.Y, 1.5) || !bgNear(s.W, 27) || !bgNear(s.LineWidth, 3) {
		t.Errorf("inset stroke = %+v, want X/Y 1.5, W 27, LineWidth 3", s)
	}
}

func TestBoxShadowNegativeSpreadPaintsNothing(t *testing.T) {
	pages := layoutSrc(t, `<body style="margin:0"><div style="width:40px;height:40px;box-shadow:0 0 0 -100px rgb(255,0,0)"></div></body>`, Options{})
	if got := shadowFills(pages, 1, 0, 0); len(got) != 0 {
		t.Errorf("negative-spread fills = %+v, want none", got)
	}
	pages = layoutSrc(t, `<body style="margin:0"><div style="width:40px;height:40px;box-shadow:0 0 calc(-1px) rgb(255,0,0)"></div></body>`, Options{})
	if got := shadowFills(pages, 1, 0, 0); len(got) != 0 {
		t.Errorf("negative calc blur fills = %+v, want none", got)
	}
}

// The first-listed shadow paints on top: its fill comes last in the
// item order.
func TestBoxShadowFirstListedOnTop(t *testing.T) {
	pages := layoutSrc(t, `<body style="margin:0"><div style="width:40px;height:40px;box-shadow:0 0 0 4px rgb(255,0,0), 0 0 0 8px rgb(0,0,255)"></div></body>`, Options{})
	var order []string
	for _, p := range pages {
		for _, it := range p.Items {
			if r, ok := it.(RectItem); ok && r.Fill != nil {
				switch {
				case r.Fill.R == 1 && r.Fill.B == 0:
					order = append(order, "red")
				case r.Fill.B == 1 && r.Fill.R == 0:
					order = append(order, "blue")
				}
			}
		}
	}
	if len(order) != 2 || order[0] != "blue" || order[1] != "red" {
		t.Errorf("paint order = %v, want [blue red]", order)
	}
}

// A one-sided shadow starts outside the image's border and padding.
func TestBoxShadowInlineImageBorderBox(t *testing.T) {
	uri := solidDataURI(t, 20, 20, "png")
	pages := layoutSrc(t, `<body style="margin:0"><div><img src="`+uri+`" style="width:40px;height:40px;margin-left:3px;padding:4px;border:2px solid black;box-shadow:1px 0 red"></div></body>`, Options{})
	got := shadowFills(pages, 1, 0, 0)
	if len(got) != 1 || !bgNear(got[0].X, 41.25) || !bgNear(got[0].H, 39) || !bgNear(got[0].W, 0.75) {
		t.Fatalf("shadow = %+v, want a 1px strip beyond the image border box", got)
	}
	img := imageItems(pages)
	if len(img) != 1 || !bgNear(img[0].X, 6.75) || !bgNear(img[0].W, 30) {
		t.Fatalf("image = %+v, want the 40px bitmap inside its margin, border and padding", img)
	}
}

// The DuckDuckGo challenge tile (Issue #484): the selection ring is
// .check:checked + img { box-shadow: 0 0 0 3px #3969ef }. The ring
// must appear only while the checkbox is checked.
func TestBoxShadowDDGCheckedRing(t *testing.T) {
	uri := solidDataURI(t, 20, 20, "png")
	src := `<style>
		.check { display: none }
		.check:checked { position: absolute; display: block }
		.check:checked + img { box-shadow: 0 0 0 3px #3969ef }
		img { width: 100px; height: 100px }
	</style><body style="margin:0"><div style="padding:10px"><label><input type="checkbox" class="check" id="c"><img src="` + uri + `"></label></div></body>`
	layout := func(checked bool) []*Page {
		doc, err := dom.Parse(strings.NewReader(src))
		if err != nil {
			t.Fatal(err)
		}
		var input *dom.Node
		var walk func(n *dom.Node)
		walk = func(n *dom.Node) {
			if n.Tag == "input" {
				input = n
			}
			for _, c := range n.Children {
				walk(c)
			}
		}
		walk(doc.Body)
		if input == nil {
			t.Fatal("no input")
		}
		input.FormChecked = &checked
		pages, err := Layout(doc, css.ComputeStyles(doc, doc.StylesheetText), invoiceFonts(t), Options{})
		if err != nil {
			t.Fatal(err)
		}
		return pages
	}
	if got := shadowFills(layout(false), 0x39/255.0, 0x69/255.0, 0xef/255.0); len(got) != 0 {
		t.Fatalf("unchecked page has a ring: %+v", got)
	}
	got := shadowFills(layout(true), 0x39/255.0, 0x69/255.0, 0xef/255.0)
	if len(got) != 1 {
		t.Fatalf("checked ring = %+v, want 1", got)
	}
	// The image is 100px = 75pt at (7.5, 7.5) (the 10px padding); the
	// ring expands it by 3px = 2.25pt on every side.
	f := got[0]
	if !bgNear(f.W, 79.5) || !bgNear(f.H, 79.5) || !bgNear(f.X, 5.25) || !bgNear(f.Y, 5.25) {
		t.Errorf("ring rect = (%v, %v, %v, %v), want (5.25, 5.25, 79.5, 79.5)", f.X, f.Y, f.W, f.H)
	}
}
