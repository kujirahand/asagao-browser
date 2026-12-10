package layout

import (
	"math"
	"strings"
	"testing"
)

func opacityNear(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// textAlpha returns the alpha of the first TextItem containing s.
func textAlpha(t *testing.T, pages []*Page, s string) float64 {
	t.Helper()
	for _, it := range textItems(pages) {
		if strings.Contains(it.Text, s) {
			return it.Color.Alpha()
		}
	}
	t.Fatalf("text %q was not painted", s)
	return 0
}

// eachPainted calls fn for every painted item with the product of the
// alphas of the opacity groups (Issue #695) it lies in.
func eachPainted(pages []*Page, fn func(it Item, group float64)) {
	for _, pg := range pages {
		var stack []float64
		group := 1.0
		for _, it := range pg.Items {
			if ci, ok := it.(ClipItem); ok {
				if ci.End {
					if n := len(stack); n > 0 {
						group = stack[n-1]
						stack = stack[:n-1]
					}
				} else {
					stack = append(stack, group)
					if a, ok := ci.Group(); ok {
						group *= a
					}
				}
				continue
			}
			fn(it, group)
		}
	}
}

func TestOpacityScalesTextAlpha(t *testing.T) {
	pages := run(t, `<body><p style="opacity:0.5">half</p><p style="opacity:50%">pct</p><p style="opacity:1">full</p>`+
		`<div style="opacity:0.5"><p style="opacity:0.5">nested</p></div>`+
		`<p style="opacity:0.5;color:rgba(0,0,0,0.5)">rgba</p>`+
		`<p style="opacity:0.5;animation:fade 1s">anim</p></body>`)
	for s, want := range map[string]float64{"half": 0.5, "pct": 0.5, "nested": 0.25, "rgba": 0.25, "anim": 1} {
		if got := textAlpha(t, pages, s); !opacityNear(got, want) {
			t.Errorf("alpha of %q = %v, want %v", s, got, want)
		}
	}
	for _, it := range textItems(pages) {
		if it.Text == "full" && it.Color.HasAlpha {
			t.Errorf("opacity:1 text gained an alpha: %+v", it.Color)
		}
	}
}

func TestOpacityScalesBoxes(t *testing.T) {
	pages := run(t, `<body><div style="opacity:0.5;width:100pt;height:40pt;background:red;border:3pt solid blue;`+
		`box-shadow:4pt 4pt 0 black"></div></body>`)
	var nFill, nLine int
	eachPainted(pages, func(it Item, g float64) {
		switch it := it.(type) {
		case RectItem:
			if it.Fill != nil {
				nFill++
				if !opacityNear(it.Fill.Alpha()*g, 0.5) {
					t.Errorf("fill alpha = %v, want 0.5 (%+v)", it.Fill.Alpha()*g, it.Fill)
				}
			}
		case LineItem:
			nLine++
			if !opacityNear(it.Color.Alpha()*g, 0.5) {
				t.Errorf("border alpha = %v, want 0.5", it.Color.Alpha()*g)
			}
		}
	})
	if nFill == 0 || nLine == 0 {
		t.Fatalf("fills = %d, border lines = %d", nFill, nLine)
	}

	pages = run(t, `<body><div style="opacity:0.5;border:3pt solid blue;border-radius:8pt;width:60pt;height:30pt"></div></body>`)
	var strokes int
	for _, r := range allRects(pages) {
		if r.Stroke != nil {
			strokes++
			if !opacityNear(r.Stroke.Alpha(), 0.5) {
				t.Errorf("rounded stroke alpha = %v, want 0.5", r.Stroke.Alpha())
			}
		}
	}
	if strokes == 0 {
		t.Error("no rounded stroke")
	}
}

func TestOpacityScalesGradientStops(t *testing.T) {
	pages := run(t, `<body><div style="opacity:0.5;height:30pt;background:linear-gradient(red, rgba(0,0,255,0.5))"></div></body>`)
	gs := gradientItems(pages)
	if len(gs) != 1 || len(gs[0].Stops) != 2 {
		t.Fatalf("gradients = %+v", gs)
	}
	if a, b := gs[0].Stops[0].Color.Alpha(), gs[0].Stops[1].Color.Alpha(); !opacityNear(a, 0.5) || !opacityNear(b, 0.25) {
		t.Errorf("stop alphas = %v, %v, want 0.5, 0.25", a, b)
	}
}

func TestOpacityImages(t *testing.T) {
	uri := testPNGDataURI(t, 20, 20)
	pages := run(t, `<body><img src="`+uri+`" style="opacity:0.5"><div style="opacity:0.5"><img src="`+uri+`" style="opacity:0.5"></div>`+
		`<img src="`+uri+`" style="opacity:1"></body>`)
	imgs := imageItems(pages)
	if len(imgs) != 3 {
		t.Fatalf("images = %d, want 3", len(imgs))
	}
	if !opacityNear(imgs[0].Alpha(), 0.5) || !opacityNear(imgs[1].Alpha(), 0.25) {
		t.Errorf("image alphas = %v, %v, want 0.5, 0.25", imgs[0].Alpha(), imgs[1].Alpha())
	}
	if imgs[2].Opacity != 0 || imgs[2].Alpha() != 1 {
		t.Errorf("opacity:1 image Opacity = %v, want unset", imgs[2].Opacity)
	}

	pages = run(t, `<body><div style="opacity:0.5;height:30pt;background:url(`+uri+`)"></div></body>`)
	bgs := bgItems(pages)
	if len(bgs) != 1 || !opacityNear(bgs[0].Alpha(), 0.5) {
		t.Errorf("background images = %+v, want one with alpha 0.5", bgs)
	}
}

func TestOpacityMarkerInlineBgAndSummary(t *testing.T) {
	pages := run(t, `<body><ul style="opacity:0.5"><li>item</li></ul>`+
		`<p style="opacity:0.5"><span style="background:yellow">hl</span></p></body>`)
	var nFill int
	eachPainted(pages, func(it Item, g float64) {
		if r, ok := it.(RectItem); ok && r.Fill != nil {
			nFill++
			if !opacityNear(r.Fill.Alpha()*g, 0.5) {
				t.Errorf("fill alpha = %v, want 0.5", r.Fill.Alpha()*g)
			}
		}
	})
	if nFill < 2 {
		t.Fatalf("fills = %d, want the marker and the inline background", nFill)
	}
	pages = run(t, `<body><details open style="opacity:0.5"><summary>sum</summary>body</details></body>`)
	var nLine int
	eachPainted(pages, func(it Item, g float64) {
		if ln, ok := it.(LineItem); ok {
			nLine++
			if !opacityNear(ln.Color.Alpha()*g, 0.5) {
				t.Errorf("disclosure marker alpha = %v, want 0.5", ln.Color.Alpha()*g)
			}
		}
	})
	if nLine == 0 {
		t.Fatal("no disclosure marker")
	}
}

func TestOpacityIframeAndControl(t *testing.T) {
	pages := run(t, `<body><iframe style="opacity:0.5" srcdoc="<p>inside</p>"></iframe></body>`)
	if got := textAlpha(t, pages, "inside"); !opacityNear(got, 0.5) {
		t.Errorf("iframe text alpha = %v, want 0.5", got)
	}
	pages = run(t, `<body><input style="opacity:0.5" value="v"><input style="opacity:0" value="w"></body>`)
	cs := pages[0].Controls
	if len(cs) != 2 {
		t.Fatalf("controls = %d, want 2", len(cs))
	}
	if !opacityNear(cs[0].TextColor.Alpha(), 0.5) {
		t.Errorf("control text alpha = %v, want 0.5", cs[0].TextColor.Alpha())
	}
	if cs[1].W <= 0 {
		t.Error("an opacity:0 control must keep its box")
	}
}

func TestOpacityZeroVariants(t *testing.T) {
	pages := run(t, `<body><p style="opacity:0%">percent</p><ul><li style="opacity:0">item</li></ul>`+
		`<p style="opacity:0;animation:fade 1s forwards">faded</p></body>`)
	got := textPos(pages[0])
	for _, s := range []string{"percent", "item", "•"} {
		if _, ok := got[s]; ok {
			t.Errorf("%q was painted", s)
		}
	}
	if rects := allRects(pages); len(rects) != 0 {
		t.Errorf("transparent list marker was painted: %+v", rects)
	}
	if _, ok := got["faded"]; !ok {
		t.Error("animated element must stay visible")
	}
}

func TestEmptyTableShrinksToFit(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><table id="empty" style="border:1pt solid red"></table>`+
		`<div id="center" style="display:table;margin:0 auto"><div style="width:60pt;height:10pt"></div></div>`+
		`<div id="sized" style="display:table;width:90pt;padding:5pt"><div style="height:10pt"></div></div></body>`)
	if w := g["empty"].Width; w > 2.01 {
		t.Errorf("empty table width = %v, want only its borders", w)
	}
	if c := g["center"]; c.Width != 60 || c.X <= 0 {
		t.Errorf("auto table = %+v, want a centered 60pt box", c)
	}
	if w := g["sized"].Width; w != 90 {
		t.Errorf("sized table width = %v, want 90 including padding", w)
	}
}

func TestInlineImageBorderBox(t *testing.T) {
	uri := testPNGDataURI(t, 200, 200)
	pages := run(t, `<body style="margin:0"><div><img src="`+uri+`" style="box-sizing:border-box;width:100pt;padding:10pt;border:5pt solid red"></div></body>`)
	images := imageItems(pages)
	if len(images) != 1 || !bgNear(images[0].W, 70) || !bgNear(images[0].H, 70) {
		t.Fatalf("image = %+v, want a 70pt bitmap inside a 100pt border box", images)
	}
}

// TestInlineBackgroundFollowsRelativeAndVisibility pins the side
// effects of giving inline background prims a source node (review of
// Issue #679): a relative offset moves the background with its text,
// and visibility:hidden suppresses the background as well as the text.
func TestInlineBackgroundFollowsRelativeAndVisibility(t *testing.T) {
	plain := run(t, `<body style="margin:0"><p><span style="background:yellow">rel</span></p></body>`)
	shifted := run(t, `<body style="margin:0"><p><span style="position:relative;top:10pt;background:yellow">rel</span></p></body>`)
	pf, sf := fills(plain), fills(shifted)
	if len(pf) != 1 || len(sf) != 1 {
		t.Fatalf("fills plain=%d shifted=%d, want 1 each", len(pf), len(sf))
	}
	if d := sf[0].Y - pf[0].Y; !bgNear(d, 10) {
		t.Errorf("relative background shift = %v, want 10", d)
	}
	pt, st := textItems(plain), textItems(shifted)
	if len(pt) != 1 || len(st) != 1 {
		t.Fatalf("texts plain=%d shifted=%d, want 1 each", len(pt), len(st))
	}
	if d := st[0].Y - pt[0].Y; !bgNear(d, 10) {
		t.Errorf("relative text shift = %v, want 10", d)
	}

	hidden := run(t, `<body><p><span style="visibility:hidden;background:yellow">hid</span></p></body>`)
	if got := fills(hidden); len(got) != 0 {
		t.Errorf("hidden inline background was painted: %+v", got)
	}
}

// TestOpacityAnimatedChildInheritsParentProduct: an animated element
// ignores its own opacity but still receives its ancestors' product.
func TestOpacityAnimatedChildInheritsParentProduct(t *testing.T) {
	pages := run(t, `<body><div style="opacity:0.5"><p style="opacity:0.5;animation:fade 1s">animchild</p></div></body>`)
	if got := textAlpha(t, pages, "animchild"); !opacityNear(got, 0.5) {
		t.Errorf("animated child alpha = %v, want 0.5 (parent only)", got)
	}
}

// TestOpacityGroup checks that an element with a partial opacity whose
// subtree paints several items wraps them in one opacity group, and that
// the items keep their own alpha (Issue #695).
func TestOpacityGroup(t *testing.T) {
	pages := run(t, `<body><div style="opacity:0.5"><div style="height:20pt;background:red"></div>`+
		`<div style="height:20pt;margin-top:-10pt;background:blue"></div></div><p>after</p></body>`)
	var groups, depth int
	var inside, outside int
	for _, it := range pages[0].Items {
		switch it := it.(type) {
		case ClipItem:
			if it.End {
				depth--
			} else if a, ok := it.Group(); ok {
				groups++
				depth++
				if !opacityNear(a, 0.5) {
					t.Errorf("group alpha = %v, want 0.5", a)
				}
			}
		case RectItem:
			if it.Fill != nil {
				if depth > 0 {
					inside++
				}
				if it.Fill.Alpha() != 1 {
					t.Errorf("fill inside group has alpha %v, want 1", it.Fill.Alpha())
				}
			}
		case TextItem:
			if depth > 0 {
				t.Errorf("text %q after the group is inside it", it.Text)
			}
			outside++
		}
	}
	if groups != 1 || inside != 2 || outside != 1 || depth != 0 {
		t.Errorf("groups = %d, fills inside = %d, texts outside = %d, depth = %d; want 1, 2, 1, 0", groups, inside, outside, depth)
	}
}

// TestOpacityGroupFrame checks that an opacity group also wraps an
// iframe: a frame paints every item of its document, so the group is
// kept (not folded into per-item alphas) when the frame document
// paints two or more items (Issue #695).
func TestOpacityGroupFrame(t *testing.T) {
	pages := layoutFrameFiles(t, map[string]string{
		"index.html": `<body><div style="opacity:0.5"><iframe src="sub.html" width="200" height="200"></iframe></div></body>`,
		"sub.html":   `<body><div style="width:40pt;height:40pt;background:red"></div><div style="width:40pt;height:40pt;background:blue;margin-top:-20pt"></div></body>`,
	}, "index.html")
	groups, fills := 0, 0
	for _, pg := range pages {
		for _, it := range pg.Items {
			if ci, ok := it.(ClipItem); ok {
				if _, isGroup := ci.Group(); isGroup {
					groups++
				}
			}
			if ri, ok := it.(RectItem); ok && ri.Fill != nil {
				fills++
				if ri.Fill.Alpha() != 1 {
					t.Errorf("frame fill has alpha %v, want 1 (group opacity must not be folded per item)", ri.Fill.Alpha())
				}
			}
		}
	}
	if groups != 1 || fills != 2 {
		t.Errorf("groups = %d, fills = %d; want 1, 2", groups, fills)
	}
}
