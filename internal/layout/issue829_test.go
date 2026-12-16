package layout

import "testing"

// Issue #829: a flex item's automatic minimum size is its min-content
// width. When that item holds a wrapping or column flex container, the
// container's min-content width is its widest item, not the sum of all
// items: a wrapping row can put each item on its own line, and a
// column stacks its items vertically. Summing them inflated the
// min-content of the .l-row__main--topNews flex item on asahi.com far
// beyond the space beside the fixed side column, so the row-reverse
// outer row froze it at that width and placed it at a negative x.

func issue829Outer(inner string) string {
	return `<body style="margin:0"><div id="outer" style="display:flex;flex-wrap:nowrap;justify-content:space-between;flex-direction:row-reverse;width:600px">` +
		`<div id="side" style="width:300px;flex-basis:300px;flex-shrink:0;min-width:300px">SIDE</div>` +
		`<div id="main" style="width:100%;padding-right:56px">` + inner + `</div></div></body>`
}

func TestIssue829WrapFlexMinContentIsWidestItem(t *testing.T) {
	item := `<div style="width:calc(50% - 16px)"><div style="width:200px">x</div></div>`
	inner := `<div id="wrap" style="display:flex;flex-wrap:wrap;justify-content:space-between">` +
		item + item + item + item + `</div>`
	boxes := tableBoxes(t, issue829Outer(inner))
	main, ok := boxes["main"]
	if !ok {
		t.Fatalf("no box for #main: %+v", boxes)
	}
	if main.X < -0.01 {
		t.Errorf("main x = %v, want >= 0 (its min-content must be the widest wrap item, not the sum of all four)", main.X)
	}
	if !flexNear(main.Width, 225) {
		t.Errorf("main width = %v, want 225 (the space beside the 225pt side column)", main.Width)
	}
}

func TestIssue829OverflowHiddenFlexItemMinIsZero(t *testing.T) {
	// The article row on asahi.com pairs a percentage-width figure
	// with overflow:hidden around a wide image with a width:100%
	// text block. The figure is a scroll container, so its automatic
	// minimum size is zero (CSS Flexbox 4.5) and the image's natural
	// width must not inflate the row's min-content.
	inner := `<div id="art" style="display:flex">` +
		`<figure id="fig" style="width:36%;overflow:hidden;margin:0"><div style="width:400px">img</div></figure>` +
		`<div id="txt" style="width:100%">News</div></div>`
	boxes := tableBoxes(t, issue829Outer(inner))
	main, ok := boxes["main"]
	if !ok {
		t.Fatalf("no box for #main: %+v", boxes)
	}
	if main.X < -0.01 {
		t.Errorf("main x = %v, want >= 0 (the overflow:hidden figure's automatic minimum is zero)", main.X)
	}
	if !flexNear(main.Width, 225) {
		t.Errorf("main width = %v, want 225 (the space beside the 225pt side column)", main.Width)
	}
	fig, ok := boxes["fig"]
	if !ok {
		t.Fatalf("no box for #fig: %+v", boxes)
	}
	if !flexNear(fig.Width, 48.44) {
		t.Errorf("fig width = %v, want 48.44 (the 36%% base of the 183pt row, shrunk proportionally with its width:100%% sibling)", fig.Width)
	}
}

func TestIssue829OverflowHiddenDefiniteWidthItemShrinks(t *testing.T) {
	// A definite width does not rescue the automatic minimum of a
	// scroll container: width:300px; overflow:hidden in a 300pt row
	// still shrinks below 300px (the width is its flex base, not a
	// floor). Without the zero minimum the item would freeze at its
	// 225pt width and the sibling would absorb the whole deficit.
	src := `<body style="margin:0"><div id="row" style="display:flex;width:400px">` +
		`<div id="fig" style="width:300px;overflow:hidden"><div style="width:400px">img</div></div>` +
		`<div id="txt" style="width:200px">News</div></div></body>`
	boxes := tableBoxes(t, src)
	fig, ok := boxes["fig"]
	if !ok {
		t.Fatalf("no box for #fig: %+v", boxes)
	}
	if !flexNear(fig.Width, 180) {
		t.Errorf("fig width = %v, want 180 (225pt base shrunk proportionally with its sibling)", fig.Width)
	}
}

func TestIssue829OverflowHiddenShrinkZeroItemKeepsContribution(t *testing.T) {
	// With flex-shrink: 0 the item cannot shrink, so its zero
	// automatic minimum is unreachable and its min-content
	// contribution must stand: the outer row freezes the main item
	// at that width and it overflows to a negative x, as a browser
	// would lay it out.
	inner := `<div id="art" style="display:flex">` +
		`<figure id="fig" style="width:36%;overflow:hidden;flex-shrink:0;margin:0"><div style="width:400px">img</div></figure>` +
		`<div id="txt" style="width:100%">News</div></div>`
	boxes := tableBoxes(t, issue829Outer(inner))
	main, ok := boxes["main"]
	if !ok {
		t.Fatalf("no box for #main: %+v", boxes)
	}
	if main.X >= -0.01 {
		t.Errorf("main x = %v, want < 0 (a flex-shrink: 0 item keeps its min-content contribution)", main.X)
	}
}

func TestIssue829OverflowHiddenExplicitMinWidthIsTheFloor(t *testing.T) {
	// The standard truncation idiom pairs overflow:hidden with an
	// explicit min-width: the min-width replaces the automatic
	// minimum, so the item's contribution is that floor (here 0),
	// not its content width.
	inner := `<div id="art" style="display:flex">` +
		`<figure id="fig" style="width:36%;overflow:hidden;min-width:0;margin:0"><div style="width:400px">img</div></figure>` +
		`<div id="txt" style="width:100%">News</div></div>`
	boxes := tableBoxes(t, issue829Outer(inner))
	main, ok := boxes["main"]
	if !ok {
		t.Fatalf("no box for #main: %+v", boxes)
	}
	if main.X < -0.01 {
		t.Errorf("main x = %v, want >= 0 (min-width: 0 replaces the automatic minimum)", main.X)
	}
	if !flexNear(main.Width, 225) {
		t.Errorf("main width = %v, want 225 (the space beside the 225pt side column)", main.Width)
	}
}

func TestIssue829OverflowYOnlyItemMinIsZero(t *testing.T) {
	// overflow-y: hidden makes overflow-x compute to auto (CSS
	// Overflow 3), so the item is a scroll container in the inline
	// axis too and its automatic minimum is still zero.
	inner := `<div id="art" style="display:flex">` +
		`<figure id="fig" style="width:36%;overflow-y:hidden;margin:0"><div style="width:400px">img</div></figure>` +
		`<div id="txt" style="width:100%">News</div></div>`
	boxes := tableBoxes(t, issue829Outer(inner))
	main, ok := boxes["main"]
	if !ok {
		t.Fatalf("no box for #main: %+v", boxes)
	}
	if main.X < -0.01 {
		t.Errorf("main x = %v, want >= 0 (overflow-y: hidden makes overflow-x compute to auto)", main.X)
	}
	if !flexNear(main.Width, 225) {
		t.Errorf("main width = %v, want 225 (the space beside the 225pt side column)", main.Width)
	}
}

func TestIssue829DefiniteWidthChildOfColumnFlexKeepsWidth(t *testing.T) {
	// A definite width is the child's contribution even when it
	// has overflow:hidden: the zero automatic minimum governs
	// shrinking in flex layout, not the contribution of a
	// fixed-width box to a column container's intrinsic width.
	inner := `<div id="col" style="display:flex;flex-direction:column">` +
		`<div style="width:400px;overflow:hidden">Head</div></div>`
	boxes := tableBoxes(t, issue829Outer(inner))
	main, ok := boxes["main"]
	if !ok {
		t.Fatalf("no box for #main: %+v", boxes)
	}
	if main.X >= -0.01 {
		t.Errorf("main x = %v, want < 0 (the 300pt fixed-width child keeps its contribution)", main.X)
	}
}

func TestIssue829TableItemKeepsContribution(t *testing.T) {
	// A table is not a scroll container even with overflow:hidden,
	// so its min-content contribution stands.
	inner := `<div id="art" style="display:flex">` +
		`<table id="tbl" style="overflow:hidden"><tr><td>VeryLongUnbreakableHeaderTextForTheTopNewsTable</td></tr></table>` +
		`<div id="txt" style="width:100%">News</div></div>`
	boxes := tableBoxes(t, issue829Outer(inner))
	main, ok := boxes["main"]
	if !ok {
		t.Fatalf("no box for #main: %+v", boxes)
	}
	if main.X >= -0.01 {
		t.Errorf("main x = %v, want < 0 (a table keeps its min-content contribution)", main.X)
	}
}

func TestIssue829ColumnFlexMinContentIsWidestItem(t *testing.T) {
	inner := `<div id="col" style="display:flex;flex-direction:column">` +
		`<div style="width:200px">a</div><div style="width:200px">b</div><div style="width:200px">c</div></div>`
	boxes := tableBoxes(t, issue829Outer(inner))
	main, ok := boxes["main"]
	if !ok {
		t.Fatalf("no box for #main: %+v", boxes)
	}
	if main.X < -0.01 {
		t.Errorf("main x = %v, want >= 0 (a column container's min-content is its widest item, not the sum)", main.X)
	}
	if !flexNear(main.Width, 225) {
		t.Errorf("main width = %v, want 225 (the space beside the 225pt side column)", main.Width)
	}
}
