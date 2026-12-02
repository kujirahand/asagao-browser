package layout

import (
	"math"
	"testing"
)

func textXs(p *Page) map[string]float64 {
	m := map[string]float64{}
	for _, it := range p.Items {
		if ti, ok := it.(TextItem); ok {
			m[ti.Text] = ti.X
		}
	}
	return m
}

func textPos(p *Page) map[string][2]float64 {
	m := map[string][2]float64{}
	for _, it := range p.Items {
		if ti, ok := it.(TextItem); ok {
			m[ti.Text] = [2]float64{ti.X, ti.Y}
		}
	}
	return m
}

func TestFloatLeftNarrowsText(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="float:left;width:100px">F<br>F<br>F<br>F<br>F<br>F</div><p style="margin:0">`+
		`aaaa bbbb cccc dddd eeee ffff gggg hhhh iiii jjjj kkkk llll mmmm nnnn oooo pppp qqqq rrrr ssss tttt uuuu vvvv wwww xxxx yyyy zzzz aaaa bbbb cccc dddd eeee ffff gggg hhhh iiii jjjj kkkk llll mmmm nnnn oooo pppp qqqq</p></body>`)
	xs := textXs(pages[0])
	if xs["F"] != 0 {
		t.Errorf("float text x = %v, want 0", xs["F"])
	}
	minX := 1e9
	for k, x := range xs {
		if k != "F" && x < minX {
			minX = x
		}
	}
	if minX < 75-0.01 {
		t.Errorf("paragraph text starts at %v, want at least the float's 75pt", minX)
	}
}

func TestFloatRightAndClear(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="float:right;width:100px">R</div><div style="clear:both">C</div></body>`)
	pos := textPos(pages[0])
	if pos["R"][0] < 400 {
		t.Errorf("right float x = %v, want near the right edge", pos["R"][0])
	}
	if !(pos["C"][1] > pos["R"][1]) {
		t.Errorf("clear:both text y = %v, want below the float's text y = %v", pos["C"][1], pos["R"][1])
	}
}

func TestFloatInTableCellStaysInCell(t *testing.T) {
	pages := run(t, `<body style="margin:0"><table><tr><td><div style="float:left;width:30px">F<br>F<br>F</div>x</td></tr></table><p style="margin:0">after</p></body>`)
	if len(pages) == 0 {
		t.Fatal("no pages")
	}
	pos := textPos(pages[0])
	if pos["after"][0] != 0 {
		t.Errorf("text after table x = %v, want 0 (float must not escape cell)", pos["after"][0])
	}
	if !(pos["after"][1] > pos["F"][1]) {
		t.Errorf("text after table y = %v, want below cell float y = %v", pos["after"][1], pos["F"][1])
	}
}

func TestFloatPercentWidthNotDoubled(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="float:left;width:50%;background:#eee">L</div><div style="float:right;width:50%;background:#ddd">R</div></body>`)
	var rects []RectItem
	for _, it := range pages[0].Items {
		if r, ok := it.(RectItem); ok && r.Fill != nil {
			rects = append(rects, r)
		}
	}
	if len(rects) != 2 {
		t.Fatalf("got %d filled rects, want 2", len(rects))
	}
	cw := pages[0].Width
	wantW := cw * 0.5
	if math.Abs(rects[0].W-wantW) > 0.5 || math.Abs(rects[0].X) > 0.5 {
		t.Errorf("left float rect = (x=%v, w=%v), want (0, %v)", rects[0].X, rects[0].W, wantW)
	}
	if math.Abs(rects[1].W-wantW) > 0.5 || math.Abs(rects[1].X-wantW) > 0.5 {
		t.Errorf("right float rect = (x=%v, w=%v), want (%v, %v)", rects[1].X, rects[1].W, wantW, wantW)
	}
}

func TestFloatUnfittableFirstWordMovesBelow(t *testing.T) {
	// Leave ~30pt beside the float so a long word cannot fit without splitting mid-word.
	pages := run(t, `<body style="margin:0"><div style="float:left;width:94%">F<br>F<br>F</div><p style="margin:0">supercalifragilistic</p></body>`)
	pos := textPos(pages[0])
	wp, ok := pos["supercalifragilistic"]
	if !ok {
		t.Fatalf("word was split instead of moving below float; items=%v", pos)
	}
	if wp[0] > 0.5 {
		t.Errorf("word x = %v, want 0 (below float)", wp[0])
	}
	if !(wp[1] > pos["F"][1]) {
		t.Errorf("word y = %v, want below float y = %v", wp[1], pos["F"][1])
	}
}

func TestClearResetsMarginCollapsing(t *testing.T) {
	pages := run(t, `<body style="margin:0">`+
		`<p style="margin:0 0 40pt 0">P1</p>`+
		`<div style="float:left;width:100pt;background:#eee">F<br>F<br>F<br>F</div>`+
		`<div style="clear:left;margin-top:20pt">C</div></body>`)
	var floatBot float64
	for _, it := range pages[0].Items {
		if r, ok := it.(RectItem); ok && r.Fill != nil {
			floatBot = r.Y + r.H
		}
	}
	pos := textPos(pages[0])
	// C's baseline should be at least floatBot + 20pt (its margin-top must not be collapsed with P1's margin-bottom).
	if pos["C"][1] < floatBot+20-0.5 {
		t.Errorf("cleared block y = %v, want >= float bottom (%v) + 20pt margin-top", pos["C"][1], floatBot)
	}
}

func TestFloatClearSideSpecific(t *testing.T) {
	pages := run(t, `<body style="margin:0">`+
		`<div style="float:left;width:80pt">L<br>L<br>L<br>L</div>`+
		`<div style="clear:right">CR</div></body>`)
	pos := textPos(pages[0])
	if pos["CR"][0] < 80-0.5 {
		t.Errorf("clear:right should stay beside left float, got x=%v", pos["CR"][0])
	}
}

func TestFloatStackDropsWhenNoRoom(t *testing.T) {
	pages := run(t, `<body style="margin:0">`+
		`<div style="float:left;width:60%">A</div>`+
		`<div style="float:left;width:60%">B</div></body>`)
	pos := textPos(pages[0])
	if pos["B"][0] != 0 {
		t.Errorf("second float x = %v, want 0", pos["B"][0])
	}
	if !(pos["B"][1] > pos["A"][1]) {
		t.Errorf("second float y = %v, want below first float y = %v", pos["B"][1], pos["A"][1])
	}
}

func TestFloatShrinkToFit(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="float:left;background:#eee">Hi</div><p style="margin:0">Next</p></body>`)
	var w float64
	for _, it := range pages[0].Items {
		if r, ok := it.(RectItem); ok && r.Fill != nil {
			w = r.W
		}
	}
	if w <= 0 || w >= 100 {
		t.Errorf("shrink-to-fit float width = %v, want small positive width", w)
	}
	pos := textPos(pages[0])
	if pos["Next"][0] < w-0.5 {
		t.Errorf("text beside shrink-to-fit float x = %v, want >= %v", pos["Next"][0], w)
	}
}

func TestFloatedLinkPreservesHref(t *testing.T) {
	pages := run(t, `<body style="margin:0"><a href="https://example.test/next" style="float:right">Next</a></body>`)
	if len(pages[0].Links) != 1 || pages[0].Links[0].Href != "https://example.test/next" {
		t.Fatalf("links = %+v, want 1 link to https://example.test/next", pages[0].Links)
	}
	lk := pages[0].Links[0]
	if lk.Node == nil || lk.Node.Tag != "a" {
		t.Errorf("link node = %+v, want <a>", lk.Node)
	}
	if lk.X < pages[0].Width/2 || lk.W <= 0 || lk.H <= 0 {
		t.Errorf("right-floated link rect = (%v,%v,%v,%v), want on the right with positive size", lk.X, lk.Y, lk.W, lk.H)
	}
}

func TestBlockAndInlineLinkNodes(t *testing.T) {
	pages := run(t, `<body style="margin:0">`+
		`<a href="https://example.test/block" style="display:block">Block</a>`+
		`<p style="margin:0"><a href="https://example.test/inline">Inline</a></p>`+
		`<p style="margin:0"><a href="https://example.test/childfloat"><span style="float:right">RF</span></a></p>`+
		`</body>`)
	want := []string{
		"https://example.test/block",
		"https://example.test/inline",
		"https://example.test/childfloat",
	}
	if len(pages[0].Links) != len(want) {
		t.Fatalf("links = %+v, want %d links", pages[0].Links, len(want))
	}
	for i, href := range want {
		lk := pages[0].Links[i]
		if lk.Href != href {
			t.Errorf("link[%d].Href = %q, want %q", i, lk.Href, href)
		}
		if lk.Node == nil || lk.Node.Tag != "a" || lk.Node.Attr["href"] != lk.Href {
			t.Errorf("link[%d].Node = %+v, want <a>", i, lk.Node)
		}
		if lk.W <= 0 || lk.H <= 0 {
			t.Errorf("link[%d] size = (%v, %v), want positive", i, lk.W, lk.H)
		}
	}
}

func TestInlineFloatInTableCellHasWidth(t *testing.T) {
	pages := run(t, `<body style="margin:0"><table><tr><td style="background:#eee"><span style="float:left">Hello</span></td></tr></table></body>`)
	var w float64
	for _, it := range pages[0].Items {
		if r, ok := it.(RectItem); ok && r.Fill != nil {
			w = r.W
		}
	}
	if w <= 10 {
		t.Errorf("table cell width containing inline float = %v, want > 10", w)
	}
}

func TestFloatedLinkNotInflatedBySiblingFloat(t *testing.T) {
	// A tall sibling float placed before a short floated <a> must not
	// inflate the <a>'s link rect: floatsBottom inside placeFloatHref
	// only sees the floats placed within that float's own BFC.
	pages := run(t, `<body style="margin:0">`+
		`<div style="float:left;width:100px;height:200px">T</div>`+
		`<a href="https://example.test/short" style="float:left;width:100px">Short</a>`+
		`</body>`)
	if len(pages[0].Links) != 1 {
		t.Fatalf("links = %+v, want 1", pages[0].Links)
	}
	lk := pages[0].Links[0]
	if lk.Node == nil || lk.Node.Attr["href"] != lk.Href {
		t.Errorf("link node = %+v, want the <a> element itself", lk.Node)
	}
	if lk.H >= 100 {
		t.Errorf("link height = %v, inflated by the sibling float (want a single line height)", lk.H)
	}
}
