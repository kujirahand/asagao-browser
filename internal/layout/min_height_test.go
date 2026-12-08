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

// minHeightBoxIn is minHeightBox with #a nested in a parent div carrying
// parentStyle, so percentage values have a definite base to resolve
// against when the parent height is specified.
func minHeightBoxIn(t *testing.T, parentStyle, style, inner string) float64 {
	t.Helper()
	g := tableBoxes(t, `<body style="margin:0"><div style="margin:0;`+parentStyle+`"><div id="a" style="margin:0;`+style+`">`+inner+`</div></div></body>`)
	b, ok := g["a"]
	if !ok {
		t.Fatalf("no box for #a: %+v", g)
	}
	return b.Height
}

func TestPercentMinHeightResolvesWithDefiniteParent(t *testing.T) {
	boxNear(t, "min-height:50% of 200", minHeightBoxIn(t, "height:200pt", "min-height:50%", ""), 100)
}

func TestPercentMaxHeightResolvesWithDefiniteParent(t *testing.T) {
	boxNear(t, "max-height:50% of 200", minHeightBoxIn(t, "height:200pt", "max-height:50%", `<div style="height:300pt"></div>`), 100)
}

func TestPercentMinHeightBorderBoxWithDefiniteParent(t *testing.T) {
	boxNear(t, "border-box min-height:50% of 200", minHeightBoxIn(t, "height:200pt", "box-sizing:border-box;min-height:50%;padding:10pt 0", ""), 100)
}

// Positioned boxes and flex items share the block layout path, so the
// clamp reaches them too (CSS applies min-height there as well). Table
// cells and form controls keep their own sizing and are not clamped.
func TestMinHeightAppliesToPositionedBox(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div id="a" style="position:absolute;min-height:100pt;width:50pt"></div></body>`)
	b, ok := g["a"]
	if !ok {
		t.Fatalf("no box for #a: %+v", g)
	}
	boxNear(t, "abspos min-height", b.Height, 100)
}

func TestMinHeightAppliesToFlexItem(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div style="display:flex"><div id="a" style="min-height:100pt">x</div></div></body>`)
	b, ok := g["a"]
	if !ok {
		t.Fatalf("no box for #a: %+v", g)
	}
	boxNear(t, "flex item min-height", b.Height, 100)
}
