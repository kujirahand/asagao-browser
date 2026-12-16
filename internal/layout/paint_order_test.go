package layout

import "testing"

// paintOrder returns the item index of each background color (as an
// r,g,b triple) and fails if any is missing.
func paintOrder(t *testing.T, src string, colors ...[3]float64) []int {
	t.Helper()
	items := run(t, src)[0].Items
	idx := make([]int, len(colors))
	for i, c := range colors {
		idx[i] = rectIndex(items, c[0], c[1], c[2])
		if idx[i] < 0 {
			t.Fatalf("color %v not found in %v", c, items)
		}
	}
	return idx
}

func assertAscending(t *testing.T, names []string, idx []int) {
	t.Helper()
	for i := 1; i < len(idx); i++ {
		if idx[i-1] >= idx[i] {
			t.Errorf("paint order: %s (item %d) should paint before %s (item %d)",
				names[i-1], idx[i-1], names[i], idx[i])
		}
	}
}

var (
	cRed   = [3]float64{1, 0, 0}
	cGreen = [3]float64{0, 1, 0}
	cBlue  = [3]float64{0, 0, 1}
	cWhite = [3]float64{1, 1, 1}
	cBlack = [3]float64{0, 0, 0}
	cYel   = [3]float64{1, 1, 0}
)

// Issue #515: a z-auto positioned form inside a z:12 context must
// paint below its own z:1 / z:2 children.
func TestPaintOrderContextChildrenAboveZAutoParent(t *testing.T) {
	idx := paintOrder(t, `<div style="position:absolute;left:0;top:0;width:200px;height:200px;z-index:12;background:#000000">`+
		`<div style="position:relative;width:150px;height:150px;background:#ffffff">`+
		`<div style="position:relative;z-index:1;width:100px;height:100px;background:#ff0000"></div>`+
		`<div style="position:absolute;z-index:2;left:10px;top:10px;width:50px;height:50px;background:#0000ff"></div>`+
		`</div></div>`, cBlack, cWhite, cRed, cBlue)
	assertAscending(t, []string{"root", "form", "z1", "z2"}, idx)
}

// Issue #502: in-flow content inside a modal context paints above
// the modal's own background.
func TestPaintOrderInFlowAboveContextRootBackground(t *testing.T) {
	idx := paintOrder(t, `<div style="position:fixed;left:0;top:0;width:200px;height:200px;z-index:15;background:#000000">`+
		`<div style="width:100px;height:50px;background:#ffff00"></div></div>`, cBlack, cYel)
	assertAscending(t, []string{"modal", "child"}, idx)
}

// A negative z-index child paints before its z-auto positioned
// parent (which is no stacking context) and before in-flow siblings.
func TestPaintOrderNegativeZ(t *testing.T) {
	idx := paintOrder(t, `<div style="position:relative;width:100px;height:100px;background:#00ff00">`+
		`<div style="position:absolute;z-index:-1;left:0;top:0;width:50px;height:50px;background:#ff0000"></div></div>`,
		cRed, cGreen)
	assertAscending(t, []string{"negative child", "z-auto parent"}, idx)

	idx = paintOrder(t, `<div style="background:#00ff00">flow</div>`+
		`<div style="position:absolute;z-index:-1;left:0;top:0;width:50px;height:50px;background:#ff0000"></div>`,
		cRed, cGreen)
	assertAscending(t, []string{"negative", "in-flow"}, idx)
}

// Inside a stacking context, the root's own background is the bottom
// of the context: even a negative z-index child paints above it
// (unlike a negative child of a z-auto parent, above). This pins the
// prefix rule for context roots: a root key must end at its context
// segment, with no local segment appended.
func TestPaintOrderNegativeChildInsideContext(t *testing.T) {
	idx := paintOrder(t, `<div style="position:absolute;left:0;top:0;z-index:5;width:200px;height:200px;background:#000000">`+
		`<div style="position:absolute;z-index:-1;left:0;top:0;width:50px;height:50px;background:#ff0000"></div>`+
		`<div style="width:100px;height:50px;background:#00ff00"></div></div>`,
		cBlack, cRed, cGreen)
	assertAscending(t, []string{"context root", "negative child", "in-flow child"}, idx)
}

// A nested context never escapes its parent: z:100 inside z:5 still
// paints below a sibling z:6 context.
func TestPaintOrderNestedContexts(t *testing.T) {
	idx := paintOrder(t, `<div style="position:absolute;left:0;top:0;z-index:6;width:50px;height:50px;background:#0000ff"></div>`+
		`<div style="position:absolute;left:0;top:0;z-index:5;width:80px;height:80px;background:#00ff00">`+
		`<div style="position:absolute;left:0;top:0;z-index:100;width:60px;height:60px;background:#ff0000"></div></div>`,
		cGreen, cRed, cBlue)
	assertAscending(t, []string{"outer z5", "inner z100", "sibling z6"}, idx)
}

// A positive z-index positioned box paints after in-flow content.
func TestPaintOrderPositiveAfterInFlow(t *testing.T) {
	idx := paintOrder(t, `<div style="position:absolute;left:0;top:0;z-index:1;width:50px;height:50px;background:#ff0000"></div>`+
		`<div style="background:#00ff00">flow</div>`, cGreen, cRed)
	assertAscending(t, []string{"in-flow", "z1"}, idx)
}

const absBox = `position:absolute;left:0;top:0;width:60px;height:60px;`

// Equal positive z siblings paint atomically in tree order: the
// first context's child must not be pushed after the second context.
func TestPaintOrderEqualZSiblingsAtomic(t *testing.T) {
	idx := paintOrder(t, `<div style="`+absBox+`z-index:1;background:#ff0000">`+
		`<div style="`+absBox+`z-index:2;background:#0000ff"></div></div>`+
		`<div style="`+absBox+`z-index:1;background:#00ff00"></div>`,
		cRed, cBlue, cGreen)
	assertAscending(t, []string{"A bg", "A child", "B bg"}, idx)
}

// Equal negative z siblings: the first subtree precedes the second
// context's background, and all precede in-flow content.
func TestPaintOrderEqualNegativeSiblingsAtomic(t *testing.T) {
	idx := paintOrder(t, `<div style="`+absBox+`z-index:-1;background:#ff0000">`+
		`<div style="`+absBox+`z-index:2;background:#0000ff"></div></div>`+
		`<div style="`+absBox+`z-index:-1;background:#00ff00"></div>`+
		`<div style="background:#ffff00">flow</div>`,
		cRed, cBlue, cGreen, cYel)
	assertAscending(t, []string{"A bg", "A child", "B bg", "in-flow"}, idx)
}

// z:0 sibling contexts paint atomically in tree order.
func TestPaintOrderZeroSiblingsAtomic(t *testing.T) {
	idx := paintOrder(t, `<div style="`+absBox+`z-index:0;background:#ff0000">`+
		`<div style="`+absBox+`z-index:1;background:#0000ff"></div></div>`+
		`<div style="`+absBox+`z-index:0;background:#00ff00"></div>`,
		cRed, cBlue, cGreen)
	assertAscending(t, []string{"A bg", "A child", "B bg"}, idx)
}

// A z:0 context and a z-auto positioned sibling share a layer and
// follow document order, in either order.
func TestPaintOrderZeroVsAutoDocumentOrder(t *testing.T) {
	idx := paintOrder(t, `<div style="`+absBox+`background:#ff0000"></div>`+
		`<div style="`+absBox+`z-index:0;background:#00ff00">`+
		`<div style="`+absBox+`z-index:1;background:#0000ff"></div></div>`,
		cRed, cGreen, cBlue)
	assertAscending(t, []string{"auto", "z0 root", "z0 child"}, idx)

	idx = paintOrder(t, `<div style="`+absBox+`z-index:0;background:#00ff00">`+
		`<div style="`+absBox+`z-index:1;background:#0000ff"></div></div>`+
		`<div style="`+absBox+`background:#ff0000"></div>`,
		cGreen, cBlue, cRed)
	assertAscending(t, []string{"z0 root", "z0 child", "auto"}, idx)
}

// Issue #827: z-index applies to flex and grid items even when they
// are not positioned (CSS Flexbox §5.4.1, CSS Grid §9.2). Yomiuri
// Shimbun's header keeps its navigation inside a static flex item
// with z-index:3041, above the header's indigo :after band at
// z-index:3040; with the item's z-index ignored, the band painted
// last and covered the navigation text.
func TestPaintOrderFlexItemZIndex(t *testing.T) {
	idx := paintOrder(t, `<div style="position:relative;width:200px;height:100px">`+
		`<div style="display:flex"><div style="z-index:2;background:#00ff00;width:100px;height:50px"></div></div>`+
		`<div style="position:absolute;left:0;top:0;width:200px;height:100px;z-index:1;background:#ff0000"></div></div>`,
		cRed, cGreen)
	assertAscending(t, []string{"positioned z1", "flex item z2"}, idx)
}

func TestPaintOrderGridItemZIndex(t *testing.T) {
	idx := paintOrder(t, `<div style="position:relative;width:200px;height:100px">`+
		`<div style="display:grid"><div style="z-index:2;background:#00ff00;width:100px;height:50px"></div></div>`+
		`<div style="position:absolute;left:0;top:0;width:200px;height:100px;z-index:1;background:#ff0000"></div></div>`,
		cRed, cGreen)
	assertAscending(t, []string{"positioned z1", "grid item z2"}, idx)
}

// A flex item with z-index:auto creates no context, as before.
func TestPaintOrderFlexItemZAutoStaysInFlow(t *testing.T) {
	idx := paintOrder(t, `<div style="position:relative;width:200px;height:100px">`+
		`<div style="display:flex"><div style="background:#00ff00;width:100px;height:50px"></div></div>`+
		`<div style="position:absolute;left:0;top:0;width:200px;height:100px;z-index:1;background:#ff0000"></div></div>`,
		cGreen, cRed)
	assertAscending(t, []string{"flex item z-auto", "positioned z1"}, idx)
}

// Issue #827: the flex/grid item rule needs no positioned element
// anywhere — two static grid items sharing a cell order purely by
// their z-index, against document order.
func TestPaintOrderGridItemsNoPositionedElements(t *testing.T) {
	idx := paintOrder(t, `<div style="display:grid">`+
		`<div style="grid-area:1/1;z-index:2;background:#00ff00;width:50px;height:50px"></div>`+
		`<div style="grid-area:1/1;z-index:1;background:#ff0000;width:50px;height:50px"></div></div>`,
		cRed, cGreen)
	assertAscending(t, []string{"grid item z1", "grid item z2"}, idx)
}
