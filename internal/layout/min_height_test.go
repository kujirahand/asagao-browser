package layout

import "testing"

// minHeightBox lays out a single #a div with the given style and body and
// returns its border-box height.
func minHeightBox(t *testing.T, style, inner string) float64 {
	t.Helper()
	g := tableBoxes(t, `<body style="margin:0"><div id="a" style="margin:0;`+style+`">`+inner+`</div></body>`)
	b, ok := g["a"]
	if !ok {
		t.Fatalf("no box for #a: %+v", g)
	}
	return b.Height
}

func TestMinHeightGrowsBox(t *testing.T) {
	boxNear(t, "min-height", minHeightBox(t, "min-height:100pt", ""), 100)
}

func TestMinHeightWithPaddingContentBox(t *testing.T) {
	boxNear(t, "content-box", minHeightBox(t, "min-height:100pt;padding:10pt 0", ""), 120)
}

func TestMinHeightWithPaddingBorderBox(t *testing.T) {
	boxNear(t, "border-box", minHeightBox(t, "box-sizing:border-box;min-height:100pt;padding:10pt 0", ""), 100)
}

func TestMaxHeightShrinksBox(t *testing.T) {
	boxNear(t, "max-height", minHeightBox(t, "max-height:80pt", `<div style="height:200pt"></div>`), 80)
}

func TestMinHeightBeatsHeight(t *testing.T) {
	boxNear(t, "height+min-height", minHeightBox(t, "height:50pt;min-height:90pt", ""), 90)
}

func TestMaxHeightCapsHeight(t *testing.T) {
	boxNear(t, "height+max-height", minHeightBox(t, "height:200pt;max-height:120pt", ""), 120)
}

func TestMinHeightWinsOverMaxHeight(t *testing.T) {
	boxNear(t, "min>max", minHeightBox(t, "min-height:150pt;max-height:100pt", ""), 150)
}

func TestNoMinMaxHeightKeepsContentHeight(t *testing.T) {
	boxNear(t, "plain", minHeightBox(t, "", `<div style="height:40pt"></div>`), 40)
}

func TestPercentMinHeightIgnoredWithIndefiniteParent(t *testing.T) {
	boxNear(t, "min-height:50%", minHeightBox(t, "min-height:50%", `<div style="height:20pt"></div>`), 20)
}
