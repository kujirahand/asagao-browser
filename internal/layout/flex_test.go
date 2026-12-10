package layout

import (
	"math"
	"strings"
	"testing"
)

func flexNear(a, b float64) bool { return math.Abs(a-b) < 0.6 }

func TestFlexRowPositions(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:300px">`+
		`<div style="width:100px">A</div><div style="width:100px">B</div><div style="width:100px">C</div></div></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["A"][0], 0) || !flexNear(pos["B"][0], 75) || !flexNear(pos["C"][0], 150) {
		t.Errorf("item x = %v %v %v, want 0/75/150", pos["A"][0], pos["B"][0], pos["C"][0])
	}
	if pos["A"][1] != pos["B"][1] || pos["B"][1] != pos["C"][1] {
		t.Errorf("items not on one line: %v", pos)
	}
}

func TestFlexGrow(t *testing.T) {
	// Shrink factors differ on purpose: a grow/shrink mix-up in the
	// distribution must change the result.
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:300px">`+
		`<div style="flex:1 3">A</div><div style="flex:3 1">B</div></div></body>`)
	pos := textPos(pages[0])
	// 225pt split 1:3 -> A is 56.25 wide, B starts there.
	if !flexNear(pos["B"][0], 56.25) {
		t.Errorf("B x = %v, want 56.25 (grow 1:3 over 225pt)", pos["B"][0])
	}
}

func TestFlexShrink(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:200px">`+
		`<div style="flex-basis:150px">A</div><div style="flex-basis:150px">B</div></div></body>`)
	pos := textPos(pages[0])
	// Two 112.5pt bases in 150pt: equal shrink -> 75pt each.
	if !flexNear(pos["B"][0], 75) {
		t.Errorf("B x = %v, want 75 (equal shrink)", pos["B"][0])
	}
}

func TestFlexPercentColumns(t *testing.T) {
	// The pure.css grid shape: a flex row of percentage columns.
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:600px">`+
		`<div style="width:25%">A</div><div style="width:25%">B</div><div style="width:50%">C</div></div></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["B"][0], 112.5) || !flexNear(pos["C"][0], 225) {
		t.Errorf("percent columns x = %v %v, want 112.5/225", pos["B"][0], pos["C"][0])
	}
}

func TestFlexItemFloatIgnored(t *testing.T) {
	// A float on a flex item has no effect: the item stays in the row.
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:300px">`+
		`<div style="float:left;width:100px">A</div><div style="width:100px">B</div></div></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["B"][0], 75) || pos["A"][1] != pos["B"][1] {
		t.Errorf("floated item broke the row: %v", pos)
	}
}

func TestFlexAnonymousTextItem(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:300px">hello<div style="width:100px">B</div></div></body>`)
	pos := textPos(pages[0])
	h, b := pos["hello"], pos["B"]
	if b[0] <= h[0] || h[1] != b[1] {
		t.Errorf("text item and div item not in a row: %v", pos)
	}
}

func TestFlexContainerHeight(t *testing.T) {
	// The container is as tall as its tallest item, and following content
	// starts below it.
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:300px">`+
		`<div style="width:100px">A<br>A<br>A</div><div style="width:100px">B</div></div><p style="margin:0">after</p></body>`)
	pos := textPos(pages[0])
	if !(pos["after"][1] > pos["B"][1]) {
		t.Errorf("after y = %v, want below the flex line (B y = %v)", pos["after"][1], pos["B"][1])
	}
}

func TestFlexBasisContentIgnoresWidth(t *testing.T) {
	// flex-basis: content sizes the item by its content even when a
	// width is set; flex-basis: auto would use the width (150pt here).
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:400px">`+
		`<div style="width:200px;flex-basis:content">AAAA</div><div>B</div></div></body>`)
	pos := textPos(pages[0])
	if pos["B"][0] >= 100 {
		t.Errorf("B x = %v, want content-sized first item (well under 150)", pos["B"][0])
	}
}

func TestFlexShrinkFreezeRedistributes(t *testing.T) {
	// A's min-content (one long word) is wider than its proportional
	// share, so A freezes and B must absorb the whole remaining
	// deficit: the two items together exactly fill the container.
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:200px">`+
		`<div style="flex-basis:150px">aaaaaaaaaaaaaaaaaaaa</div>`+
		`<div style="flex-basis:150px;background:#00f">b</div></div></body>`)
	var rect *RectItem
	for _, it := range pages[0].Items {
		if r, ok := it.(RectItem); ok {
			r := r
			rect = &r
		}
	}
	if rect == nil {
		t.Fatal("no background rect for item B")
	}
	if rect.X <= 90 {
		t.Errorf("B x = %v, want A frozen above its 75pt equal share", rect.X)
	}
	if want := 150 - rect.X; !flexNear(rect.W, want) {
		t.Errorf("B width = %v, want %v (container minus A)", rect.W, want)
	}
}

func TestFlexTableItemWidth(t *testing.T) {
	// A table flex item is laid out at its flex-resolved width, not
	// at its natural shrink-to-fit width.
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:400px">`+
		`<table style="flex-basis:100px;background:#00f"><tr><td>aaaaaaaaaaaaaaaaaaaaaaaaaaaaaa</td></tr></table>`+
		`<div>B</div></div></body>`)
	found := false
	for _, it := range pages[0].Items {
		if r, ok := it.(RectItem); ok {
			found = true
			if !flexNear(r.W, 75) {
				t.Errorf("table item width = %v, want 75 (flex-basis 100px)", r.W)
			}
		}
	}
	if !found {
		t.Fatal("no background rect for the table item")
	}
}

func TestFlexIframeItemWidth(t *testing.T) {
	// An iframe flex item uses its flex-resolved width, not the
	// default 300px frame width.
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:400px">`+
		`<iframe style="flex-basis:100px" srcdoc="<p>hi</p>"></iframe>`+
		`<div>B</div></div></body>`)
	clips := iframeClips(pages[0])
	if len(clips) != 1 {
		t.Fatalf("clips = %d, want 1", len(clips))
	}
	if !flexNear(clips[0].W, 75) {
		t.Errorf("iframe item width = %v, want 75 (flex-basis 100px)", clips[0].W)
	}
}

func TestFlexWrap(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;flex-wrap:wrap;width:200px">`+
		`<div style="width:100px">A</div><div style="width:100px">B</div><div style="width:100px">C</div></div></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["B"][0], 75) || pos["A"][1] != pos["B"][1] {
		t.Errorf("first line wrong: %v", pos)
	}
	if !flexNear(pos["C"][0], 0) || !(pos["C"][1] > pos["A"][1]) {
		t.Errorf("wrapped item = %v, want x=0 on the next line", pos["C"])
	}
}

func TestFlexGap(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:300px;column-gap:20px">`+
		`<div style="width:100px">A</div><div style="width:100px">B</div></div></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["B"][0], 90) {
		t.Errorf("B x = %v, want 90 (75 + 15pt gap)", pos["B"][0])
	}
}

func TestFlexJustify(t *testing.T) {
	one := func(jc string) map[string][2]float64 {
		pages := run(t, `<body style="margin:0"><div style="display:flex;width:300px;justify-content:`+jc+`">`+
			`<div style="width:100px">A</div><div style="width:100px">B</div></div></body>`)
		return textPos(pages[0])
	}
	if pos := one("flex-end"); !flexNear(pos["A"][0], 75) {
		t.Errorf("flex-end A x = %v, want 75", pos["A"][0])
	}
	if pos := one("center"); !flexNear(pos["A"][0], 37.5) {
		t.Errorf("center A x = %v, want 37.5", pos["A"][0])
	}
	if pos := one("space-between"); !flexNear(pos["B"][0], 150) {
		t.Errorf("space-between B x = %v, want 150", pos["B"][0])
	}
}

func TestFlexAlignStretchAndCenter(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:300px">`+
		`<div style="width:100px;background:#f00">A</div><div style="width:100px">B<br>B<br>B</div></div></body>`)
	var rectH float64
	for _, it := range pages[0].Items {
		if r, ok := it.(RectItem); ok && r.H > rectH {
			rectH = r.H
		}
	}
	pos := textPos(pages[0])
	lineH := pos["B"][1] // first B line; the third B line sits 2 lines lower
	_ = lineH
	// The stretched item's background covers the whole line: at least
	// three text lines tall (a single line is well under 30pt).
	if rectH < 30 {
		t.Errorf("stretched background height = %v, want >= 30 (3 lines)", rectH)
	}
	pages = run(t, `<body style="margin:0"><div style="display:flex;width:300px;align-items:center">`+
		`<div style="width:100px">A</div><div style="width:100px">B<br>B<br>B</div></div></body>`)
	pos = textPos(pages[0])
	firstB := 1e9
	for _, it := range pages[0].Items {
		if ti, ok := it.(TextItem); ok && ti.Text == "B" && ti.Y < firstB {
			firstB = ti.Y
		}
	}
	if !(pos["A"][1] > firstB) {
		t.Errorf("centered A y = %v, want below the first B line y = %v", pos["A"][1], firstB)
	}
}

func TestFlexAutoMargin(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:300px">`+
		`<div style="width:50px">A</div><div style="width:50px;margin-left:auto">B</div></div></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["B"][0], 187.5) {
		t.Errorf("B x = %v, want 187.5 (pushed to the right edge)", pos["B"][0])
	}
}

func TestFlexRowReverseJustify(t *testing.T) {
	// In row-reverse the main-start edge is the right: flex-start
	// packs the (reversed) items to the right, flex-end to the left.
	one := func(jc string) map[string][2]float64 {
		pages := run(t, `<body style="margin:0"><div style="display:flex;flex-direction:row-reverse;width:300px;justify-content:`+jc+`">`+
			`<div style="width:100px">A</div><div style="width:100px">B</div></div></body>`)
		return textPos(pages[0])
	}
	if pos := one("flex-start"); !flexNear(pos["A"][0], 150) || !flexNear(pos["B"][0], 75) {
		t.Errorf("row-reverse flex-start = %v, want A 150 / B 75 (packed right)", pos)
	}
	if pos := one("flex-end"); !flexNear(pos["A"][0], 75) || !flexNear(pos["B"][0], 0) {
		t.Errorf("row-reverse flex-end = %v, want A 75 / B 0 (packed left)", pos)
	}
}

func TestFlexCrossAxisAutoMargin(t *testing.T) {
	// margin-top: auto pushes the short item to the bottom of the
	// line, ahead of any align-items value.
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:300px">`+
		`<div style="width:100px;margin-top:auto">A</div><div style="width:100px">B<br>B<br>B</div></div></body>`)
	pos := textPos(pages[0])
	firstB := 1e9
	for _, it := range pages[0].Items {
		if ti, ok := it.(TextItem); ok && ti.Text == "B" && ti.Y < firstB {
			firstB = ti.Y
		}
	}
	if !(pos["A"][1] > firstB+20) {
		t.Errorf("auto-top A y = %v, want near the line bottom (first B y = %v)", pos["A"][1], firstB)
	}
}

func TestFlexColumn(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;flex-direction:column;width:300px">`+
		`<div style="background:#f00">A</div><div>B</div></div></body>`)
	pos := textPos(pages[0])
	if !(pos["B"][1] > pos["A"][1]) {
		t.Errorf("column items not stacked: %v", pos)
	}
	// Default align-items: stretch makes the first item's background as
	// wide as the container (225pt).
	w := 0.0
	for _, it := range pages[0].Items {
		if r, ok := it.(RectItem); ok {
			w = max(w, r.W)
		}
	}
	if !flexNear(w, 225) {
		t.Errorf("stretched item width = %v, want 225", w)
	}
}

func TestFlexColumnCenter(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;flex-direction:column;width:300px;align-items:center">`+
		`<div style="width:100px">A</div></div></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["A"][0], 75) {
		t.Errorf("centered column item x = %v, want 75", pos["A"][0])
	}
}

// TestFlexWikiShape is the Issue #83 regression: a floated box inside a
// block inside a flex item must narrow the text beside it, and the flex
// container must grow to contain the float (the item is a BFC, so the
// float does not leak into the following paragraph either).
func TestFlexWikiShape(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex"><div style="width:100%">`+
		`<div style="float:left;width:100px">F<br>F<br>F</div>`+
		`<p style="margin:0">aaaa bbbb cccc dddd eeee ffff gggg hhhh iiii jjjj kkkk llll mmmm nnnn oooo pppp qqqq rrrr ssss tttt</p>`+
		`</div></div><p style="margin:0">after</p></body>`)
	var besideX, afterX, afterY float64
	besideX = -1
	for _, it := range pages[0].Items {
		ti, ok := it.(TextItem)
		if !ok {
			continue
		}
		if strings.HasPrefix(ti.Text, "aaaa") {
			besideX = ti.X
		}
		if ti.Text == "after" {
			afterX, afterY = ti.X, ti.Y
		}
	}
	if besideX < 74 {
		t.Errorf("text beside float starts at x = %v, want >= 74 (float is 75 wide)", besideX)
	}
	if afterY < 40 || afterX != 0 {
		t.Errorf("after = %v,%v, want below the contained float at x=0", afterX, afterY)
	}
}

func TestFlexLineStaysOnOnePage(t *testing.T) {
	// The filler leaves less room than the 10-line item needs, so the
	// whole line must move to page 2 instead of splitting mid-item.
	filler := ""
	for i := 0; i < 64; i++ {
		filler += "x<br>"
	}
	pages := run(t, `<body style="margin:0"><div>`+filler+`</div>`+
		`<div style="display:flex"><div style="width:100px">A<br>A<br>A<br>A<br>A<br>A<br>A<br>A<br>A<br>A</div>`+
		`<div style="width:100px">B</div></div></body>`)
	pageOfA := -1
	countA := 0
	for pi, p := range pages {
		for _, it := range p.Items {
			if ti, ok := it.(TextItem); ok && ti.Text == "A" {
				if pageOfA < 0 {
					pageOfA = pi
				}
				if pi == pageOfA {
					countA++
				}
			}
		}
	}
	if pageOfA != 1 || countA != 10 {
		t.Errorf("item A starts on page %d with %d of 10 lines there, want all 10 on page 1 (index 1)", pageOfA, countA)
	}
}

func flexRects(p *Page) []RectItem {
	var out []RectItem
	for _, it := range p.Items {
		if r, ok := it.(RectItem); ok {
			out = append(out, r)
		}
	}
	return out
}

func TestFlexColumnJustifyFixedHeight(t *testing.T) {
	one := func(jc string) RectItem {
		pages := run(t, `<body style="margin:0"><div style="display:flex;flex-direction:column;height:200px;justify-content:`+jc+`">`+
			`<div style="background:#00f">A</div></div></body>`)
		rs := flexRects(pages[0])
		if len(rs) != 1 {
			t.Fatalf("rects = %d, want 1", len(rs))
		}
		return rs[0]
	}
	if r := one("flex-start"); !flexNear(r.Y, 0) {
		t.Errorf("flex-start y = %v, want 0", r.Y)
	}
	if r := one("flex-end"); r.Y < 120 {
		t.Errorf("flex-end y = %v, want near the 150pt bottom", r.Y)
	}
	if r := one("center"); r.Y < 50 || r.Y > 90 {
		t.Errorf("center y = %v, want near the middle of 150pt", r.Y)
	}
}

func TestFlexColumnBasisAndGrow(t *testing.T) {
	// flex-basis sets the base height in a column; flex-grow then
	// distributes the fixed container height's free space.
	pages := run(t, `<body style="margin:0"><div style="display:flex;flex-direction:column;height:300px">`+
		`<div style="flex-basis:50px;background:#00f">A</div>`+
		`<div style="flex-basis:50px;flex-grow:1;background:#0f0">B</div></div></body>`)
	rs := flexRects(pages[0])
	if len(rs) != 2 {
		t.Fatalf("rects = %d, want 2", len(rs))
	}
	if !flexNear(rs[0].H, 37.5) || !flexNear(rs[1].Y, 37.5) || !flexNear(rs[1].H, 187.5) {
		t.Errorf("rects = %+v, want A h37.5 at 0, B h187.5 at 37.5", rs)
	}
}

func TestFlexColumnBasisIsNotWidth(t *testing.T) {
	// In a column, flex-basis is the main (vertical) size; the cross
	// width of a flex-start item is its max-content width.
	pages := run(t, `<body style="margin:0"><div style="display:flex;flex-direction:column;align-items:flex-start">`+
		`<div style="flex-basis:200px;background:#00f">A</div></div></body>`)
	rs := flexRects(pages[0])
	if len(rs) != 1 {
		t.Fatalf("rects = %d, want 1", len(rs))
	}
	if rs[0].W > 30 {
		t.Errorf("item width = %v, want max-content (flex-basis must not widen it)", rs[0].W)
	}
	if !flexNear(rs[0].H, 150) {
		t.Errorf("item height = %v, want 150 (flex-basis 200px)", rs[0].H)
	}
}

func TestFlexColumnReverseFixedHeight(t *testing.T) {
	// column-reverse packs from the bottom: the first item sits at
	// the bottom of a fixed-height container.
	pages := run(t, `<body style="margin:0"><div style="display:flex;flex-direction:column-reverse;height:200px">`+
		`<div style="background:#00f">A</div><div style="background:#0f0">B</div></div></body>`)
	rs := flexRects(pages[0])
	if len(rs) != 2 {
		t.Fatalf("rects = %d, want 2", len(rs))
	}
	// Rects are emitted in layout order (A first, then B).
	if rs[0].Y < 120 || rs[1].Y > rs[0].Y {
		t.Errorf("rects = %+v, want A at the bottom, B above it", rs)
	}
}

func TestFlexItemLinks(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex">`+
		`<a href="https://example.test/home" style="display:inline-flex"><span>Home</span></a>`+
		`<a href="https://example.test/search" style="margin-left:auto">Search</a>`+
		`</div><div style="display:flex">`+
		`<a href="https://example.test/floated" style="float:right">Right</a>`+
		`</div></body>`)
	if len(pages[0].Links) != 3 {
		t.Fatalf("links = %+v, want 3 links", pages[0].Links)
	}
	want := []string{
		"https://example.test/home",
		"https://example.test/search",
		"https://example.test/floated",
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
	if pages[0].Links[1].X < pages[0].Width/2 {
		t.Errorf("margin-left:auto link x = %v, want on the right side of page width %v", pages[0].Links[1].X, pages[0].Width)
	}
}

func TestFlexContainerLink(t *testing.T) {
	pages := run(t, `<body style="margin:0">`+
		`<a href="https://example.test/flexbox" style="display:flex"><span>One</span><span>Two</span></a>`+
		`</body>`)
	if len(pages[0].Links) != 1 {
		t.Fatalf("links = %+v, want exactly 1 link", pages[0].Links)
	}
	lk := pages[0].Links[0]
	if lk.Href != "https://example.test/flexbox" {
		t.Errorf("link href = %q, want %q", lk.Href, "https://example.test/flexbox")
	}
	if lk.Node == nil || lk.Node.Tag != "a" || lk.Node.Attr["href"] != lk.Href {
		t.Errorf("link node = %+v, want the <a> element itself", lk.Node)
	}
	if lk.W <= 0 || lk.H <= 0 {
		t.Errorf("link size = (%v, %v), want positive", lk.W, lk.H)
	}
}

const flexGapIcon = `<span style="display:flex;font-size:20px"><svg width="1em" height="1em" viewBox="0 0 20 20"><path d="M0 0L20 10L0 20Z"/></svg></span>`

func checkFlexGapSingleText(t *testing.T, gap string, icons int) {
	t.Helper()
	pages := run(t, `<body style="margin:0"><div style="display:flex">`+
		`<div style="display:inline-flex;gap:`+gap+`"><span>NHKトップへ</span>`+
		strings.Repeat(flexGapIcon, icons)+`</div></div></body>`)
	pos := textPos(pages[0])
	if _, ok := pos["NHKトップへ"]; !ok {
		t.Errorf("text items = %v, want \"NHKトップへ\" as one item (dropping the gap from the intrinsic width splits it into \"NHKトップ\" and \"へ\")", pos)
	}
}

func TestFlexNestedContainerGapWidth(t *testing.T) {
	checkFlexGapSingleText(t, "10px", 1)
}

func TestFlexNestedContainerGapThreeItems(t *testing.T) {
	checkFlexGapSingleText(t, "10px", 2)
}

func TestFlexNestedContainerNoGap(t *testing.T) {
	checkFlexGapSingleText(t, "0px", 1)
}

// The nested container's width must grow by exactly the gaps: comparing
// gap:0 with gap:10px cancels the font-dependent text width, so the
// delta is 7.5pt per gap regardless of the test font.
func TestFlexNestedContainerGapWidthDelta(t *testing.T) {
	width := func(gap string, icons int) float64 {
		pages := run(t, `<body style="margin:0"><div style="display:flex">`+
			`<div style="display:inline-flex;background:#ff0000;gap:`+gap+`"><span>NHKトップへ</span>`+
			strings.Repeat(flexGapIcon, icons)+`</div></div></body>`)
		fs := fills(pages)
		if len(fs) != 1 {
			t.Fatalf("fills = %v, want the one container background", fs)
		}
		return fs[0].W
	}
	if d := width("10px", 1) - width("0px", 1); !flexNear(d, 7.5) {
		t.Errorf("width delta for one 10px gap = %v, want 7.5", d)
	}
	if d := width("10px", 2) - width("0px", 2); !flexNear(d, 15) {
		t.Errorf("width delta for two 10px gaps = %v, want 15", d)
	}
}

// A column-direction container's gaps are vertical: they must not
// widen its intrinsic width (Issue #367 added gaps only for rows).
func TestFlexColumnContainerGapNotInWidth(t *testing.T) {
	width := func(gap string) float64 {
		pages := run(t, `<body style="margin:0"><div style="display:flex">`+
			`<div style="display:inline-flex;flex-direction:column;background:#ff0000;gap:`+gap+`">`+
			`<div style="width:50px">A</div><div style="width:30px">B</div></div></div></body>`)
		fs := fills(pages)
		if len(fs) != 1 {
			t.Fatalf("fills = %v, want the one container background", fs)
		}
		return fs[0].W
	}
	if d := width("10px") - width("0px"); !flexNear(d, 0) {
		t.Errorf("column container width delta for a 10px gap = %v, want 0", d)
	}
}

// nestedFlexWidth returns the background width of an inline-flex
// container (as a flex item) with the given gap and children.
func nestedFlexWidth(t *testing.T, gap, children string) float64 {
	t.Helper()
	pages := run(t, `<body style="margin:0"><div style="display:flex">`+
		`<div style="display:inline-flex;background:#ff0000;gap:`+gap+`">`+children+`</div></div></body>`)
	fs := fills(pages)
	if len(fs) != 1 {
		t.Fatalf("fills = %v, want the one container background", fs)
	}
	return fs[0].W
}

// flexItemCount's segmentation, locked through width deltas against
// gap:0 (which cancel the font-dependent content widths).
func TestFlexItemCountSegmentation(t *testing.T) {
	// Text, element, text: two anonymous items around the element,
	// so three items and two gaps.
	seg := `abc<span style="width:50px"></span>def`
	if d := nestedFlexWidth(t, "10px", seg) - nestedFlexWidth(t, "0px", seg); !flexNear(d, 15) {
		t.Errorf("text/element/text width delta = %v, want 15 (two gaps)", d)
	}
	// A whitespace-only run between elements is not an item: one gap.
	ws := `<span style="width:50px">A</span>   <span style="width:50px">B</span>`
	if d := nestedFlexWidth(t, "10px", ws) - nestedFlexWidth(t, "0px", ws); !flexNear(d, 7.5) {
		t.Errorf("whitespace-run width delta = %v, want 7.5 (one gap)", d)
	}
	// A display:none element neither counts nor splits the text run:
	// abc and def stay one anonymous item, so no gap at all.
	none := `abc<span style="display:none"></span>def`
	if d := nestedFlexWidth(t, "10px", none) - nestedFlexWidth(t, "0px", none); !flexNear(d, 0) {
		t.Errorf("display:none width delta = %v, want 0 (one item, no gap)", d)
	}
	// A percentage gap is cyclic in intrinsic sizing and contributes
	// nothing, like a percentage width.
	pct := `<span style="width:50px">A</span><span style="width:50px">B</span>`
	if d := nestedFlexWidth(t, "10%", pct) - nestedFlexWidth(t, "0%", pct); !flexNear(d, 0) {
		t.Errorf("percentage gap width delta = %v, want 0", d)
	}
}

func TestFlexNestedContainerInlineItemsGap(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex">`+
		`<a style="display:inline-flex;gap:10px"><span>NHKトップへ</span><span>→</span></a></div></body>`)
	pos := textPos(pages[0])
	if _, ok := pos["NHKトップへ"]; !ok {
		t.Errorf("text items = %v, want \"NHKトップへ\" as one item (the gap between the two inline flex items must be counted in the intrinsic width)", pos)
	}
}

func TestRowFlexCentersIconWithinMinHeight(t *testing.T) {
	boxes := tableBoxes(t, `<body style="margin:0"><label id="button" style="display:inline-flex;align-items:center;min-height:44px;border:1px solid"><span id="icon" style="width:20px;height:20px"></span></label></body>`)
	button, buttonOK := boxes["button"]
	icon, iconOK := boxes["icon"]
	if !buttonOK || !iconOK {
		t.Fatalf("missing box: %+v", boxes)
	}
	boxNear(t, "icon center", icon.Y+icon.Height/2, button.Y+button.Height/2)
}

func TestNestedFlexItemReservesButtonMinimumWidth(t *testing.T) {
	boxes := tableBoxes(t, `<body style="margin:0"><div style="display:flex"><nav id="nav"><div style="display:flex"><label id="button" style="display:inline-flex;min-width:44px"><span style="display:block;width:20px;height:20px"></span></label></div></nav><div id="next" style="width:40px;height:20px">Next</div></div></body>`)
	button, buttonOK := boxes["button"]
	next, nextOK := boxes["next"]
	if !buttonOK || !nextOK {
		t.Fatalf("missing box: %+v", boxes)
	}
	boxNear(t, "next item starts after button", next.X, button.X+button.Width)
}
