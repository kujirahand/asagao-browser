package layout

import "testing"

// Issue #830: Asahi's breaking-news tab is a grid container with
// grid-template-rows: auto 176px and min-height: 216px. The first
// row holds only absolutely positioned tab headers, so its content
// height is 0; browsers still give the row 40px because the
// container's min-height stretches the auto track (align-content:
// stretch is the default). Without the stretch the 176px body row
// starts at the container top and the header paints over its first
// entry, and entries past the body's clip are cut off.
func TestGridMinHeightStretchesAutoRow830(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="position:relative;display:grid;min-height:216px;width:300px;grid-template-rows:auto 176px;grid-template-columns:50% 50%;grid-template-areas:'box1 box2' 'box3 box3'">`+
		`<h2 style="position:absolute;top:0;height:40px;width:100%;margin:0;font-size:15px;grid-area:box1">HEAD</h2>`+
		`<div style="grid-area:box3;height:176px;overflow-y:scroll;font-size:15px">BODY</div></div></body>`)
	pos := textPos(pages[0])
	head, okH := pos["HEAD"]
	body, okB := pos["BODY"]
	if !okH || !okB {
		t.Fatalf("missing text positions: %v", pos)
	}
	// Positions are points (1px = 0.75pt): the stretch is
	// 216px - 176px = 40px = 30pt.
	if d := body[1] - head[1]; !flexNear(d, 30) {
		t.Fatalf("BODY starts %vpt below HEAD, want 30pt (40px auto row stretched by min-height): head=%v body=%v", d, head, body)
	}
}

// border-box min-height: the stretch target is the content-box
// height (min-height minus vertical padding), per resolveBoxHeight.
func TestGridBorderBoxMinHeightStretch830(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="position:relative;display:grid;box-sizing:border-box;padding:20px 0;min-height:256px;width:300px;grid-template-rows:auto 176px;grid-template-columns:50% 50%;grid-template-areas:'box1 box2' 'box3 box3'">`+
		`<h2 style="position:absolute;top:0;height:40px;width:100%;margin:0;font-size:15px;grid-area:box1">HEAD</h2>`+
		`<div style="grid-area:box3;height:176px;overflow-y:scroll;font-size:15px">BODY</div></div></body>`)
	pos := textPos(pages[0])
	head, okH := pos["HEAD"]
	body, okB := pos["BODY"]
	if !okH || !okB {
		t.Fatalf("missing text positions: %v", pos)
	}
	// Content target is 256px - 40px padding = 216px; the auto row
	// gets 216px - 176px = 40px = 30pt, as in the content-box case.
	// HEAD is absolutely positioned from the padding box (the
	// container top), while the grid content starts below the 20px
	// (15pt) top padding, so the baseline gap is 15 + 30 = 45pt.
	// (With the pre-fix resolveLen target of 256px the row would
	// have grown by 60pt and the gap would be 75pt.)
	if d := body[1] - head[1]; !flexNear(d, 45) {
		t.Fatalf("BODY starts %vpt below HEAD, want 45pt (border-box min-height): head=%v body=%v", d, head, body)
	}
}

// A percentage min-height resolves against the containing block's
// definite height, not the grid's own height.
func TestGridPercentMinHeightStretch830(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="height:400px"><div style="display:grid;min-height:100%;width:300px;grid-template-rows:auto 100px;grid-template-columns:100%">`+
		`<div style="font-size:15px">A</div><div style="font-size:15px">B</div></div></div></body>`)
	pos := textPos(pages[0])
	a, okA := pos["A"]
	b, okB := pos["B"]
	if !okA || !okB {
		t.Fatalf("missing text positions: %v", pos)
	}
	// min-height is 400px = 300pt; row 2 is 100px = 75pt, so the
	// auto row stretches to 225pt and B sits at 225pt + A's offset.
	if want := 225 + a[1]; !flexNear(b[1], want) {
		t.Fatalf("B at y=%v, want %v (%% min-height against parent): a=%v", b[1], want, a)
	}
}

// max-height clamps the stretch target: rows must not be stretched
// to the unclamped height.
func TestGridMaxHeightClampsStretch830(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:grid;height:300px;max-height:150px;width:300px;grid-template-rows:auto 100px;grid-template-columns:100%">`+
		`<div style="font-size:15px">A</div><div style="font-size:15px">B</div></div></body>`)
	pos := textPos(pages[0])
	a, okA := pos["A"]
	b, okB := pos["B"]
	if !okA || !okB {
		t.Fatalf("missing text positions: %v", pos)
	}
	// Target is 150px = 112.5pt; row 2 is 75pt, so the auto row
	// stretches to 37.5pt and B sits at 37.5pt + A's offset.
	if want := 37.5 + a[1]; !flexNear(b[1], want) {
		t.Fatalf("B at y=%v, want %v (max-height clamps stretch): a=%v", b[1], want, a)
	}
}

// min-content rows are not stretchable: only auto tracks grow.
func TestGridMinContentRowNotStretched830(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:grid;height:200px;width:300px;grid-template-rows:min-content auto;grid-template-columns:100%">`+
		`<div style="font-size:15px">A</div><div style="font-size:15px">B</div></div></body>`)
	pos := textPos(pages[0])
	_, okA := pos["A"]
	b, okB := pos["B"]
	if !okA || !okB {
		t.Fatalf("missing text positions: %v", pos)
	}
	// Row 1 stays at its content height (one 15px line, 16.29pt:
	// B's baseline was 29.34 when A is at 13.05 in the sibling
	// tests), so B's baseline stays at 29.34pt even though row 2
	// absorbs all the leftover height below it.
	if !flexNear(b[1], 29.34) {
		t.Fatalf("B at y=%v, want 29.34 (min-content row must not stretch)", b[1])
	}
}

// A definite-height grid container likewise stretches its auto
// rows to fill the height (align-content: stretch).
func TestGridDefiniteHeightStretchesAutoRow830(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:grid;height:300px;width:300px;grid-template-rows:auto 100px;grid-template-columns:100%">`+
		`<div style="font-size:15px">A</div><div style="font-size:15px">B</div></div></body>`)
	pos := textPos(pages[0])
	a, okA := pos["A"]
	b, okB := pos["B"]
	if !okA || !okB {
		t.Fatalf("missing text positions: %v", pos)
	}
	// Row 1 is auto; the leftover of 300px - 100px = 200px = 150pt
	// goes to it, so B's baseline is at 150pt plus the same
	// baseline offset A has.
	if want := 150 + a[1]; !flexNear(b[1], want) {
		t.Fatalf("B at y=%v, want %v (auto row stretched to fill 300px height): a=%v", b[1], want, a)
	}
}
