package layout

import (
	"math"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// posNear asserts two coordinates agree within half a point.
func posNear(t *testing.T, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 0.6 {
		t.Errorf("%s = %.2f, want %.2f", what, got, want)
	}
}

// fillRect returns the first filled RectItem of the first page.
func fillRect(t *testing.T, pages []*Page) RectItem {
	t.Helper()
	for _, it := range pages[0].Items {
		if r, ok := it.(RectItem); ok && r.Fill != nil {
			return r
		}
	}
	t.Fatalf("no filled rect in %v", pages[0].Items)
	return RectItem{}
}

// The issue's acceptance case: an absolutely positioned box lands at
// the specified coordinates (300px = 225pt, 200px = 150pt) and the
// following sibling closes up as if the box were not in flow.
func TestAbsolutePositionAndSiblingClosesUp(t *testing.T) {
	pages := run(t, `<div style="position:absolute;left:300px;top:200px;width:40px">A</div><div>B</div>`)
	items := textItems(pages)
	a := findItemText(t, items, "A")
	posNear(t, "A.x", a.X, 225)
	if a.Y < 150 || a.Y > 175 {
		t.Errorf("A.y (baseline) = %.2f, want within (150, 175)", a.Y)
	}
	ctrl := textItems(run(t, `<div>B</div>`))
	b := findItemText(t, items, "B")
	cb := findItemText(t, ctrl, "B")
	posNear(t, "B.x vs control", b.X, cb.X)
	posNear(t, "B.y vs control", b.Y, cb.Y)
}

// A relative box draws shifted but leaves the flow (and its siblings)
// exactly where they were.
func TestRelativeShiftLeavesFlowAlone(t *testing.T) {
	pages := run(t, `<div style="position:relative;left:40px;top:30px">R</div><div>S</div>`)
	items := textItems(pages)
	ctrl := textItems(run(t, `<div>R</div><div>S</div>`))
	r, cr := findItemText(t, items, "R"), findItemText(t, ctrl, "R")
	posNear(t, "R.x shift", r.X, cr.X+30)   // 40px
	posNear(t, "R.y shift", r.Y, cr.Y+22.5) // 30px
	s, cs := findItemText(t, items, "S"), findItemText(t, ctrl, "S")
	posNear(t, "S.x unchanged", s.X, cs.X)
	posNear(t, "S.y unchanged", s.Y, cs.Y)
}

// right and bottom win over the static position and resolve negatively.
func TestRelativeRightBottomShift(t *testing.T) {
	pages := run(t, `<div style="position:relative;right:20px;bottom:10px">R</div>`)
	items := textItems(pages)
	ctrl := textItems(run(t, `<div>R</div>`))
	r, cr := findItemText(t, items, "R"), findItemText(t, ctrl, "R")
	posNear(t, "R.x", r.X, cr.X-15)  // -20px
	posNear(t, "R.y", r.Y, cr.Y-7.5) // -10px
}

// An absolutely positioned child resolves against the padding box of
// its nearest positioned ancestor, not the page.
func TestAbsoluteInsideRelativeParent(t *testing.T) {
	const child = `<div style="position:absolute;left:10px;top:10px">C</div>`
	pages := run(t, `<div style="position:relative;margin-left:100px;width:200px">P`+child+`</div>`)
	c := findItemText(t, textItems(pages), "C")
	// 6pt is the UA body margin (8px); then the parent's margin and
	// the child's left inset.
	posNear(t, "C.x inside relative parent", c.X, 6+75+7.5)

	pages = run(t, `<div style="margin-left:100px;width:200px">P`+child+`</div>`)
	c = findItemText(t, textItems(pages), "C")
	posNear(t, "C.x without positioned ancestor", c.X, 7.5) // page is the containing block
}

// right/bottom anchor against the page: A4 is 595.28 x 841.89pt with
// zero margins in these tests.
func TestAbsoluteRightBottomAgainstPage(t *testing.T) {
	pages := run(t, `<div style="position:absolute;right:0;bottom:0;width:40px;background:#ff0000">Z</div>`)
	z := findItemText(t, textItems(pages), "Z")
	posNear(t, "Z.x", z.X, 595.28-30) // 40px box flush right
	r := fillRect(t, pages)
	posNear(t, "rect right edge", r.X+r.W, 595.28)
	if bottom := r.Y + r.H; bottom < 841.89-25 || bottom > 841.89+0.6 {
		t.Errorf("rect bottom = %.2f, want at the page bottom (841.89)", bottom)
	}
}

// position:fixed uses the initial containing block even inside a
// positioned ancestor.
func TestFixedUsesPageNotAncestor(t *testing.T) {
	pages := run(t, `<div style="position:relative;margin-left:100px;width:200px">P<div style="position:fixed;left:10px;top:10px">F</div></div>`)
	f := findItemText(t, textItems(pages), "F")
	posNear(t, "F.x", f.X, 7.5)
}

// An absolutely positioned box inside another one resolves against the
// outer box.
func TestAbsoluteNested(t *testing.T) {
	pages := run(t, `<div style="position:absolute;left:100px;top:100px;width:200px">O<div style="position:absolute;left:10px;top:10px">I</div></div>`)
	i := findItemText(t, textItems(pages), "I")
	posNear(t, "I.x", i.X, 75+7.5) // outer left 100px + inner left 10px
}

// left+right with an auto width stretches the box; an explicit height
// applies to positioned boxes.
func TestAbsoluteStretchAndHeight(t *testing.T) {
	pages := run(t, `<div style="position:relative;width:200px"><div style="position:absolute;left:10px;right:10px;height:100px;background:#00ff00">S</div></div>`)
	r := fillRect(t, pages)
	posNear(t, "stretch x", r.X, 6+7.5) // body margin + left inset
	posNear(t, "stretch w", r.W, 150-15) // 200px parent - 2*10px insets
	posNear(t, "explicit height", r.H, 75)
}

// With only one inset set, an auto width shrinks to fit the content:
// a badge anchored to the top right of a card is as wide as its label,
// not as wide as the card.
func TestAbsoluteShrinkToFit(t *testing.T) {
	pages := run(t, `<div style="position:relative;width:200px"><div style="position:absolute;top:0;right:0;background:#ff0000;padding:2px">B</div></div>`)
	r := fillRect(t, pages)
	posNear(t, "badge right edge", r.X+r.W, 6+150) // body margin + parent width
	if r.W > 40 {
		t.Errorf("badge width = %.2f, want shrink-to-fit (well under 40)", r.W)
	}
}

// With no insets at all, an absolutely positioned box takes its static
// position: where it would have been laid out in flow.
func TestAbsoluteStaticPositionFallback(t *testing.T) {
	pages := run(t, `<div>X</div><div style="position:absolute">Y</div>`)
	y := findItemText(t, textItems(pages), "Y")
	ctrl := textItems(run(t, `<div>X</div><div>Y</div>`))
	cy := findItemText(t, ctrl, "Y")
	posNear(t, "Y.x static", y.X, cy.X)
	posNear(t, "Y.y static", y.Y, cy.Y)
}

// Absolutely positioned children of a flex container are not flex
// items and do not disturb the items' layout.
func TestAbsoluteChildOfFlexContainer(t *testing.T) {
	const items = `<div>1</div><div>2</div>`
	pages := run(t, `<div style="display:flex;position:relative;width:300px">`+items+`<div style="position:absolute;left:5px;top:5px">F</div></div>`)
	got := textItems(pages)
	ctrl := textItems(run(t, `<div style="display:flex;position:relative;width:300px">`+items+`</div>`))
	two, ctwo := findItemText(t, got, "2"), findItemText(t, ctrl, "2")
	posNear(t, "flex item 2 x", two.X, ctwo.X)
	f := findItemText(t, got, "F")
	posNear(t, "F.x", f.X, 6+3.75) // body margin + 5px against the container
}

// position:relative on an inline box shifts its own drawing only;
// the text around it stays put. Nested relative inlines accumulate.
func TestInlineRelativeShift(t *testing.T) {
	ctrl := run(t, `<p>AA <span>BB</span> CC</p>`)
	test := run(t, `<p>AA <span style="position:relative;left:20px">BB</span> CC</p>`)
	cb := findItemText(t, textItems(ctrl), "BB")
	tb := findItemText(t, textItems(test), "BB")
	posNear(t, "inline relative dx", tb.X-cb.X, 15)
	posNear(t, "inline relative dy", tb.Y-cb.Y, 0)
	findTrimmed := func(items []TextItem, s string) TextItem {
		for _, it := range items {
			if strings.TrimSpace(it.Text) == s {
				return it
			}
		}
		t.Fatalf("text %q not found", s)
		return TextItem{}
	}
	cc := findTrimmed(textItems(ctrl), "CC")
	tc := findTrimmed(textItems(test), "CC")
	posNear(t, "following text x", tc.X-cc.X, 0)

	nested := run(t, `<p>AA <span style="position:relative;left:10px"><span style="position:relative;left:10px">BB</span></span></p>`)
	nb := findItemText(t, textItems(nested), "BB")
	posNear(t, "nested inline relative dx", nb.X-cb.X, 15)
}

// The extent of out-of-flow content is measured from final
// positions: a relative ancestor shifting its absolute child up must
// shrink the continuous page, not leave the unshifted extent behind.
func TestRelativeShiftMovesAbsExtent(t *testing.T) {
	child := `<div style="position:absolute;top:2000px">A</div>`
	plain := runContinuous(t, `<div style="position:relative">`+child+`</div>`)
	up := runContinuous(t, `<div style="position:relative;top:-100px">`+child+`</div>`)
	if !(up[0].Height < plain[0].Height-50) {
		t.Errorf("heights: plain %.0f, shifted up %.0f; want the upward shift to shrink the page", plain[0].Height, up[0].Height)
	}
	down := runContinuous(t, `<div style="position:relative;top:100px">`+child+`</div>`)
	if !(down[0].Height > plain[0].Height+50) {
		t.Errorf("heights: plain %.0f, shifted down %.0f; want the downward shift to grow the page", plain[0].Height, down[0].Height)
	}
}

// A fixed element inside a root-level absolutely positioned element
// is deferred back into the root context during that context's own
// flush; it must still be laid out, against the page.
func TestFixedInsideAbsoluteAtRoot(t *testing.T) {
	pages := run(t, `<div style="position:absolute;left:10px;top:10px">O<div style="position:fixed;left:20px;top:20px">F</div></div>`)
	f := findItemText(t, textItems(pages), "F")
	posNear(t, "F.x", f.X, 15) // 20px against the page, not 10px + 20px
}

func runContinuous(t *testing.T, src string) []*Page {
	t.Helper()
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	styles := css.ComputeStyles(doc, doc.StylesheetText)
	pages, err := Layout(doc, styles, fonts, Options{
		PageWidth: 595.28, PageHeight: 841.89, BaseDir: "../../testdata", Continuous: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

// A relative shift is paint-only: however far it moves the drawing,
// it must not grow the continuous page. An absolutely positioned box,
// by contrast, does extend the page to cover it.
func TestRelativeShiftDoesNotExtendContinuousPage(t *testing.T) {
	pages := runContinuous(t, `<div style="position:relative;top:100000px">R</div><div>B</div>`)
	if len(pages) != 1 {
		t.Fatalf("pages = %d, want 1", len(pages))
	}
	if pages[0].Height > 2000 {
		t.Errorf("page height = %.0f, want the flow height only (relative shift leaked into it)", pages[0].Height)
	}
	pages = runContinuous(t, `<div style="position:absolute;top:2000px">A</div>`)
	if pages[0].Height < 1400 {
		t.Errorf("page height = %.0f, want it extended past 1500 (2000px) for the absolute box", pages[0].Height)
	}
}

// A percentage top on a relative box resolves against the
// containing block's height when that height is definite (an
// explicit height here): 50% of 200px is 100px = 75pt.
func TestRelativePercentTopDefiniteHeight(t *testing.T) {
	ctrl := run(t, `<div style="height:200px"><div>R</div></div>`)
	test := run(t, `<div style="height:200px"><div style="position:relative;top:50%">R</div></div>`)
	cr := findItemText(t, textItems(ctrl), "R")
	tr := findItemText(t, textItems(test), "R")
	posNear(t, "R.y percent shift", tr.Y-cr.Y, 75)
	posNear(t, "R.x unchanged", tr.X, cr.X)
}

// With an indefinite (auto) containing-block height, a percentage
// top still resolves to 0, as in CSS 2.1.
func TestRelativePercentTopIndefiniteHeight(t *testing.T) {
	ctrl := run(t, `<div><div>R</div><div>S</div></div>`)
	test := run(t, `<div><div style="position:relative;top:50%">R</div><div>S</div></div>`)
	cr := findItemText(t, textItems(ctrl), "R")
	tr := findItemText(t, textItems(test), "R")
	posNear(t, "R.y unshifted", tr.Y, cr.Y)
}

// rectIndex returns the index of the first filled RectItem with
// the given color in a page's items, or -1.
func rectIndex(items []Item, r, g, b float64) int {
	for i, it := range items {
		if ri, ok := it.(RectItem); ok && ri.Fill != nil &&
			ri.Fill.R == r && ri.Fill.G == g && ri.Fill.B == b {
			return i
		}
	}
	return -1
}

// z-index orders the painting of overlapping positioned boxes:
// the higher z-index paints later (on top) regardless of document
// order, and a negative z-index paints behind in-flow content.
func TestZIndexPaintOrder(t *testing.T) {
	pages := run(t, `<div style="position:absolute;left:0;top:0;width:50px;height:50px;background:#0000ff;z-index:2"></div>`+
		`<div style="position:absolute;left:0;top:0;width:50px;height:50px;background:#ff0000;z-index:1"></div>`)
	items := pages[0].Items
	red, blue := rectIndex(items, 1, 0, 0), rectIndex(items, 0, 0, 1)
	if red < 0 || blue < 0 {
		t.Fatalf("rects not found: red %d blue %d in %v", red, blue, items)
	}
	if red > blue {
		t.Errorf("paint order: z-index 1 (item %d) should paint before z-index 2 (item %d)", red, blue)
	}

	pages = run(t, `<div style="background:#00ff00">flow</div>`+
		`<div style="position:absolute;left:0;top:0;width:50px;height:50px;background:#ff0000;z-index:-1"></div>`)
	items = pages[0].Items
	red, green := rectIndex(items, 1, 0, 0), rectIndex(items, 0, 1, 0)
	if red < 0 || green < 0 {
		t.Fatalf("rects not found: red %d green %d", red, green)
	}
	if red > green {
		t.Errorf("paint order: negative z-index (item %d) should paint behind in-flow content (item %d)", red, green)
	}
}

// A sticky box stays in flow (its siblings do not close up) and is
// a containing block for its positioned descendants.
func TestStickyInFlowContainingBlock(t *testing.T) {
	pages := run(t, `<div style="position:sticky;top:0">S<div style="position:absolute;left:10px;top:10px">C</div></div><div>T</div>`)
	items := textItems(pages)
	ctrl := textItems(run(t, `<div>S</div><div>T</div>`))
	ct := findItemText(t, ctrl, "T")
	tt := findItemText(t, items, "T")
	posNear(t, "T.y after sticky", tt.Y, ct.Y)
	c := findItemText(t, items, "C")
	posNear(t, "C.x inside sticky", c.X, 6+7.5) // body margin + left inset against the sticky box
}

// An absolutely positioned box nested inside inline elements is
// taken out of flow and placed against its containing block; the
// text around it stays in the line.
func TestAbsoluteNestedInsideInline(t *testing.T) {
	pages := run(t, `<p>AA <span><b style="position:absolute;left:100px;top:50px">X</b></span> BB</p>`)
	items := textItems(pages)
	x := findItemText(t, items, "X")
	posNear(t, "X.x", x.X, 75)
	found := false
	for _, it := range items {
		if strings.Contains(it.Text, "BB") {
			found = true
		}
	}
	if !found {
		t.Errorf("following inline text BB missing: %v", items)
	}
}

// The static position of an abspos flex child follows the flex
// container's justify-content: with flex-end, the sole-item
// position is at the container's main-end edge, not its origin.
func TestFlexStaticPositionJustifyEnd(t *testing.T) {
	pages := run(t, `<div style="display:flex;justify-content:flex-end;position:relative;width:300px"><div style="position:absolute;width:40px;background:#ff0000">F</div></div>`)
	r := fillRect(t, pages)
	posNear(t, "abs flex child right edge", r.X+r.W, 6+225) // body margin + 300px container
}

// A fixed box repeats on every page of paged output, at the same
// page-relative position.
func TestFixedRepeatsOnEveryPage(t *testing.T) {
	pages := run(t, `<div style="position:fixed;left:0;top:0;width:40px;height:40px;background:#ff0000"></div>`+
		`<p style="page-break-after:always">one</p><p>two</p>`)
	if len(pages) < 2 {
		t.Fatalf("pages = %d, want at least 2", len(pages))
	}
	for i, pg := range pages[:2] {
		idx := rectIndex(pg.Items, 1, 0, 0)
		if idx < 0 {
			t.Errorf("page %d: fixed rect not painted", i)
			continue
		}
		ri := pg.Items[idx].(RectItem)
		posNear(t, "fixed rect y", ri.Y, pages[0].Items[rectIndex(pages[0].Items, 1, 0, 0)].(RectItem).Y)
	}
}

// With both top and bottom set and an auto height, an abspos box
// stretches between the insets, as it does horizontally.
func TestAbsoluteVerticalStretch(t *testing.T) {
	pages := run(t, `<div style="position:relative;width:200px;height:200px"><div style="position:absolute;top:10px;bottom:10px;left:0;width:40px;background:#00ff00">S</div></div>`)
	r := fillRect(t, pages)
	posNear(t, "stretch height", r.H, 150-15) // 200px parent - 2*10px insets
}

// A positioned ancestor that comes from a class rule (not an inline
// style) works the same, and the deferred box does not leak into the
// following page content in paged output.
func TestAbsoluteDoesNotCreatePages(t *testing.T) {
	pages := run(t, `<style>.a{position:absolute;left:10px;top:10px}</style><div class="a">A</div><div>B</div>`)
	if len(pages) != 1 {
		t.Fatalf("pages = %d, want 1", len(pages))
	}
	a := findItemText(t, textItems(pages), "A")
	posNear(t, "A.x", a.X, 7.5)
}

// A fixed overlay with height:100% and width:100% resolves its
// percentage height against the initial containing block even when
// the element is empty (e.g. a drawer backdrop).
func TestFixedPercentHeightOverlay(t *testing.T) {
	pages := runContinuous(t, `<div style="position:fixed;left:0;top:0;width:100%;height:100%;background:#102a43"></div>`)
	r := fillRect(t, pages)
	posNear(t, "overlay width", r.W, 595.28)
	posNear(t, "overlay height", r.H, 841.89)
}

// An absolutely positioned child with a percentage height resolves
// against its positioned ancestor's height, while an in-flow block's
// percentage height stays indefinite (auto).
func TestAbsolutePercentHeight(t *testing.T) {
	pages := run(t, `<div style="position:relative;width:200px;height:200px"><div style="position:absolute;left:0;top:0;width:40px;height:50%;background:#00ff00"></div></div>`)
	r := fillRect(t, pages)
	posNear(t, "abs 50% height", r.H, 75) // 50% of 200px (150pt)

	// In-flow percentage heights resolve against a definite
	// containing block height (Issue #390): 50% of 200px.
	inFlow := run(t, `<div style="height:200px"><div style="height:50%;background:#ff0000"></div></div>`)
	ir := fillRect(t, inFlow)
	posNear(t, "in-flow 50% height", ir.H, 75)

	// A calc() mixing a percentage with an absolute term resolves
	// the same way: 50% of 200px + 20px = 120px.
	inFlowCalc := run(t, `<div style="height:200px"><div style="height:calc(50% + 20px);background:#ff0000"></div></div>`)
	cr := fillRect(t, inFlowCalc)
	posNear(t, "in-flow calc(50% + 20px) height", cr.H, 90)

	// With an auto-height parent the percentage stays indefinite:
	// the empty block paints nothing.
	inFlowAuto := run(t, `<div><div style="height:50%;background:#ff0000"></div></div>`)
	if idx := rectIndex(inFlowAuto[0].Items, 1, 0, 0); idx >= 0 {
		t.Errorf("in-flow percentage-height block under an auto parent painted rect %+v, want auto (0 height)", inFlowAuto[0].Items[idx])
	}

	// An absolutely positioned box is the CSS 2.1 §10.5 exception: its
	// percentage height resolves against the containing block's final
	// height even when that height is content-determined (auto).
	autoCB := run(t, `<div style="position:relative"><div style="height:200px"></div><div style="position:absolute;left:0;top:0;width:40px;height:50%;background:#00ff00"></div></div>`)
	r2 := fillRect(t, autoCB)
	posNear(t, "abs 50% of auto-height CB", r2.H, 75)
}
