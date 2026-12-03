package layout

import (
	"math"
	"testing"
)

// colGap returns the distance between the text starts of two cells,
// which equals the width of the first cell's column when both cells
// carry the default padding.
func colGap(t *testing.T, src, a, b string) float64 {
	t.Helper()
	p := layoutTable(t, src, Options{})[0]
	x := tableTexts(p)
	ta, okA := x[a]
	tb, okB := x[b]
	if !okA || !okB {
		t.Fatalf("cells %q / %q not found in %v", a, b, x)
	}
	return tb.X - ta.X
}

// Widths below are CSS pixels in the source; the engine lays out in
// points at 1px = 0.75pt, so the expectations are the pt values.
func colNear(t *testing.T, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 2 {
		t.Errorf("%s: got %.1f, want %.1f", what, got, want)
	}
}

func TestColWidthStyle(t *testing.T) {
	src := `<table style="width:400px"><colgroup><col style="width:100px"><col></colgroup>` +
		`<tr><td>aa</td><td>bb</td></tr></table>`
	colNear(t, "col style width", colGap(t, src, "aa", "bb"), 75)
}

func TestColWidthAttribute(t *testing.T) {
	src := `<table style="width:400px"><colgroup><col width="120"><col></colgroup>` +
		`<tr><td>aa</td><td>bb</td></tr></table>`
	colNear(t, "col width attr", colGap(t, src, "aa", "bb"), 90)
}

func TestColWidthPercent(t *testing.T) {
	src := `<table style="width:400px"><colgroup><col style="width:25%"><col></colgroup>` +
		`<tr><td>aa</td><td>bb</td></tr></table>`
	colNear(t, "col percent width", colGap(t, src, "aa", "bb"), 75)
}

func TestColSpan(t *testing.T) {
	src := `<table style="width:400px"><colgroup><col span="2" style="width:80px"><col></colgroup>` +
		`<tr><td>aa</td><td>bb</td><td>cc</td></tr></table>`
	colNear(t, "span col 1", colGap(t, src, "aa", "bb"), 60)
	colNear(t, "span col 2", colGap(t, src, "bb", "cc"), 60)
}

func TestColgroupSpanAndWidth(t *testing.T) {
	src := `<table style="width:400px"><colgroup span="2" width="60"></colgroup>` +
		`<tr><td>aa</td><td>bb</td><td>cc</td></tr></table>`
	colNear(t, "colgroup span col 1", colGap(t, src, "aa", "bb"), 45)
	colNear(t, "colgroup span col 2", colGap(t, src, "bb", "cc"), 45)
}

func TestColgroupWidthIgnoredWithCols(t *testing.T) {
	src := `<table style="width:400px"><colgroup width="300"><col style="width:50px"><col></colgroup>` +
		`<tr><td>aa</td><td>bb</td></tr></table>`
	colNear(t, "colgroup width ignored", colGap(t, src, "aa", "bb"), 37.5)
}

func TestColWiderCellWins(t *testing.T) {
	// A cell prescribing a wider width than the col wins, as when
	// several cells share a column.
	src := `<table style="width:400px"><colgroup><col style="width:60px"><col></colgroup>` +
		`<tr><td style="width:150px">aa</td><td>bb</td></tr></table>`
	colNear(t, "cell wider than col", colGap(t, src, "aa", "bb"), 112.5)
}
