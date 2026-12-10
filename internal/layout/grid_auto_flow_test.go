package layout

import (
	"math"
	"testing"
)

// Issue #438: grid-auto-flow: column fills the implicit rows and then
// adds auto-sized columns, so the grid grows sideways (GitHub's top
// page marquee), and width: max-content sizes such a grid to its
// content instead of the containing block.

const flowList = `ul{display:grid;margin:0;padding:0;list-style:none}li{display:block;margin:0;padding:0}`

func gridBoxes(t *testing.T, src string) map[string]BoxGeometry {
	t.Helper()
	_, g := buttonLayout(t, src)
	return g
}

func gridBox(t *testing.T, g map[string]BoxGeometry, id string) BoxGeometry {
	t.Helper()
	b, ok := g[id]
	if !ok {
		t.Fatalf("no BoxGeometry for #%s: %+v", id, g)
	}
	return b
}

func gridNear(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %v, want %v (±%v)", name, got, want, tol)
	}
}

func TestGridAutoFlowColumnSingleRow(t *testing.T) {
	g := gridBoxes(t, `<style>`+flowList+`</style><body style="margin:0">`+
		`<ul id="ul" style="grid-auto-flow:column;width:370pt">`+
		`<li id="a"><div style="width:100pt;height:30pt"></div></li>`+
		`<li id="b"><div style="width:150pt;height:30pt"></div></li>`+
		`<li id="c"><div style="width:120pt;height:30pt"></div></li>`+
		`</ul></body>`)
	ids := []string{"a", "b", "c"}
	widths := []float64{100, 150, 120}
	first := gridBox(t, g, "a")
	prevX := math.Inf(-1)
	for i, id := range ids {
		b := gridBox(t, g, id)
		gridNear(t, id+" y", b.Y, first.Y, 0.01)
		if b.X <= prevX {
			t.Errorf("%s x = %v, want > %v (side by side)", id, b.X, prevX)
		}
		prevX = b.X
		gridNear(t, id+" width", b.Width, widths[i], 1)
	}
	gridNear(t, "ul height", gridBox(t, g, "ul").Height, 30, 1)
}

// Auto tracks stretch equally to fill a definite container width
// (Chrome: three content tracks of 100/150/120 in a 670pt container
// come out 200/250/220). With width: max-content there is no surplus
// and no stretch (see TestGridAutoFlowColumnMaxContentWidth).
func TestGridAutoFlowColumnStretch(t *testing.T) {
	g := gridBoxes(t, `<style>`+flowList+`</style><body style="margin:0">`+
		`<ul id="ul" style="grid-auto-flow:column;width:670pt">`+
		`<li id="a"><div style="width:100pt;height:30pt"></div></li>`+
		`<li id="b"><div style="width:150pt;height:30pt"></div></li>`+
		`<li id="c"><div style="width:120pt;height:30pt"></div></li>`+
		`</ul></body>`)
	gridNear(t, "a width", gridBox(t, g, "a").Width, 200, 1)
	gridNear(t, "b width", gridBox(t, g, "b").Width, 250, 1)
	gridNear(t, "c width", gridBox(t, g, "c").Width, 220, 1)
	gridNear(t, "c x", gridBox(t, g, "c").X, 450, 1)
}

func TestGridAutoFlowColumnMaxContentWidth(t *testing.T) {
	g := gridBoxes(t, `<style>`+flowList+`</style><body style="margin:0"><div style="width:500pt">`+
		`<ul id="ul" style="grid-auto-flow:column;width:max-content">`+
		`<li><div style="width:100pt;height:30pt"></div></li>`+
		`<li><div style="width:150pt;height:30pt"></div></li>`+
		`<li><div style="width:120pt;height:30pt"></div></li>`+
		`</ul></div></body>`)
	gridNear(t, "ul width", gridBox(t, g, "ul").Width, 370, 2)
}

func TestGridAutoFlowColumnRowSpan(t *testing.T) {
	g := gridBoxes(t, `<style>`+flowList+`</style><body style="margin:0">`+
		`<ul id="ul" style="grid-auto-flow:column">`+
		`<li id="a" style="grid-row:1 / span 2"><div style="width:100pt;height:30pt"></div></li>`+
		`<li id="b"><div style="width:50pt;height:20pt"></div></li>`+
		`<li id="c"><div style="width:50pt;height:20pt"></div></li>`+
		`</ul></body>`)
	a, b, c := gridBox(t, g, "a"), gridBox(t, g, "b"), gridBox(t, g, "c")
	gridNear(t, "c x", c.X, b.X, 0.01)
	if c.Y <= b.Y {
		t.Errorf("c y = %v, want below b (%v)", c.Y, b.Y)
	}
	if b.X <= a.X {
		t.Errorf("b x = %v, want right of a (%v)", b.X, a.X)
	}
	gridNear(t, "ul height", gridBox(t, g, "ul").Height, math.Max(30, 20+20), 1)
}

func TestGridRowFlowUnchanged(t *testing.T) {
	g := gridBoxes(t, `<style>`+flowList+`</style><body style="margin:0"><ul>`+
		`<li id="a"><div style="width:100pt;height:30pt"></div></li>`+
		`<li id="b"><div style="width:100pt;height:30pt"></div></li>`+
		`</ul></body>`)
	if a, b := gridBox(t, g, "a"), gridBox(t, g, "b"); b.Y <= a.Y {
		t.Errorf("row flow: b y = %v, want below a (%v)", b.Y, a.Y)
	}
}

// fill returns n copies of v, for columnFlowPlace's per-item inputs.
func fill(n, v int) []int {
	s := make([]int, n)
	for i := range s {
		s[i] = v
	}
	return s
}

func checkPlaced(t *testing.T, cols, rows []int, want [][2]int) {
	t.Helper()
	for i, w := range want {
		if cols[i] != w[0] || rows[i] != w[1] {
			t.Errorf("item %d at (%d,%d), want (%d,%d)", i, cols[i], rows[i], w[0], w[1])
		}
	}
}

func TestColumnFlowPlace(t *testing.T) {
	// GitHub's marquee shape: every item is grid-row: 1 / span 2.
	cols, rows, ncols, nrows := columnFlowPlace([]int{2, 2, 2}, []int{0, 0, 0}, fill(3, 1), fill(3, -1), false)
	if ncols != 3 || nrows != 2 {
		t.Fatalf("ncols, nrows = %d, %d, want 3, 2", ncols, nrows)
	}
	for i := range cols {
		if cols[i] != i || rows[i] != 0 {
			t.Errorf("item %d at (%d,%d), want (%d,0)", i, cols[i], rows[i], i)
		}
	}
	// Auto items fill the rows a spanning item set up, column by column.
	cols, rows, ncols, _ = columnFlowPlace([]int{2, 1, 1, 1}, []int{0, -1, -1, -1}, fill(4, 1), fill(4, -1), false)
	checkPlaced(t, cols, rows, [][2]int{{0, 0}, {1, 0}, {1, 1}, {2, 0}})
	if ncols != 3 {
		t.Errorf("ncols = %d, want 3", ncols)
	}
}

func TestColumnFlowPlaceDefiniteColumn(t *testing.T) {
	// The second item asks for the third column; the cursor follows
	// it, so the third item goes after it rather than back to column 1.
	cols, rows, ncols, nrows := columnFlowPlace(fill(3, 1), fill(3, -1), fill(3, 1), []int{-1, 2, -1}, false)
	checkPlaced(t, cols, rows, [][2]int{{0, 0}, {2, 0}, {3, 0}})
	if ncols != 4 || nrows != 1 {
		t.Errorf("ncols, nrows = %d, %d, want 4, 1", ncols, nrows)
	}
	// A definite column whose rows are all taken gets a new row band.
	cols, rows, _, nrows = columnFlowPlace(fill(2, 1), fill(2, -1), fill(2, 1), []int{0, 0}, false)
	checkPlaced(t, cols, rows, [][2]int{{0, 0}, {0, 1}})
	if nrows != 2 {
		t.Errorf("nrows = %d, want 2", nrows)
	}
	// Items definite on both axes go first, exactly where they ask;
	// the auto item then skips their cell.
	cols, rows, _, _ = columnFlowPlace(fill(2, 1), []int{-1, 0}, fill(2, 1), []int{-1, 0}, false)
	checkPlaced(t, cols, rows, [][2]int{{1, 0}, {0, 0}})
	// A column span occupies every column it crosses.
	cols, rows, ncols, _ = columnFlowPlace(fill(2, 1), fill(2, -1), []int{2, 1}, fill(2, -1), false)
	checkPlaced(t, cols, rows, [][2]int{{0, 0}, {2, 0}})
	if ncols != 3 {
		t.Errorf("ncols = %d, want 3", ncols)
	}
}

func TestColumnFlowPlaceDense(t *testing.T) {
	// Two rows: A takes (0,0), B spans both rows so it cannot fit under
	// A and moves to column 1, leaving a hole at (0,1).
	spans := []int{1, 2, 1}
	sparse, sparseRows, _, _ := columnFlowPlace(spans, fill(3, -1), fill(3, 1), fill(3, -1), false)
	checkPlaced(t, sparse, sparseRows, [][2]int{{0, 0}, {1, 0}, {2, 0}})
	dense, denseRows, _, _ := columnFlowPlace(spans, fill(3, -1), fill(3, 1), fill(3, -1), true)
	checkPlaced(t, dense, denseRows, [][2]int{{0, 0}, {1, 0}, {0, 1}})
}

func boxesOverlap(a, b BoxGeometry) bool {
	const eps = 0.01
	return a.X+a.Width > b.X+eps && b.X+b.Width > a.X+eps &&
		a.Y+a.Height > b.Y+eps && b.Y+b.Height > a.Y+eps
}

func TestGridAutoFlowColumnDefiniteColumn(t *testing.T) {
	g := gridBoxes(t, `<style>`+flowList+`</style><body style="margin:0">`+
		`<ul id="ul" style="grid-auto-flow:column">`+
		`<li id="a"><div style="width:50pt;height:20pt"></div></li>`+
		`<li id="b"><div style="width:50pt;height:20pt"></div></li>`+
		`<li id="c"><div style="width:50pt;height:20pt"></div></li>`+
		`<li id="d" style="grid-column:3"><div style="width:50pt;height:20pt"></div></li>`+
		`</ul></body>`)
	ids := []string{"a", "b", "c", "d"}
	boxes := map[string]BoxGeometry{}
	for _, id := range ids {
		boxes[id] = gridBox(t, g, id)
	}
	if boxes["d"].X <= boxes["b"].X {
		t.Errorf("d x = %v, want right of b (%v)", boxes["d"].X, boxes["b"].X)
	}
	gridNear(t, "d x", boxes["d"].X, boxes["c"].X, 0.01)
	for i, p := range ids {
		for _, q := range ids[i+1:] {
			if boxesOverlap(boxes[p], boxes[q]) {
				t.Errorf("%s %+v overlaps %s %+v", p, boxes[p], q, boxes[q])
			}
		}
	}
}

func TestGridAutoFlowColumnDense(t *testing.T) {
	src := func(flow string) string {
		return `<style>` + flowList + `</style><body style="margin:0">` +
			`<ul id="ul" style="grid-auto-flow:` + flow + `">` +
			`<li id="a"><div style="width:50pt;height:20pt"></div></li>` +
			`<li id="b" style="grid-row:span 2"><div style="width:50pt;height:40pt"></div></li>` +
			`<li id="c"><div style="width:50pt;height:20pt"></div></li>` +
			`</ul></body>`
	}
	g := gridBoxes(t, src("column"))
	if c, b := gridBox(t, g, "c"), gridBox(t, g, "b"); c.X <= b.X {
		t.Errorf("sparse: c x = %v, want a new column right of b (%v)", c.X, b.X)
	}
	g = gridBoxes(t, src("column dense"))
	a, c := gridBox(t, g, "a"), gridBox(t, g, "c")
	gridNear(t, "dense: c x", c.X, a.X, 0.01)
	if c.Y <= a.Y {
		t.Errorf("dense: c y = %v, want below a (%v)", c.Y, a.Y)
	}
}

func TestGridItemWidthMaxContent(t *testing.T) {
	g := gridBoxes(t, `<body style="margin:0">`+
		`<div style="display:grid;grid-template-columns:300pt 300pt">`+
		`<div id="a" style="width:max-content"><div style="width:100pt;height:10pt"></div></div>`+
		`<div id="b"><div style="height:10pt"></div></div>`+
		`</div></body>`)
	gridNear(t, "a width", gridBox(t, g, "a").Width, 100, 1)
}
