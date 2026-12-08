package layout

import "testing"

// Issue #547: an absolutely positioned descendant must not widen the
// max-content / shrink-to-fit width of its parent.

func absposWidthCase(t *testing.T, wrap string) float64 {
	t.Helper()
	pages := run(t, `<body style="margin:0">`+wrap)
	return textPos(pages[0])["B"][0]
}

func TestFlexItemWidthIgnoresAbsoluteChild(t *testing.T) {
	for _, position := range []string{"absolute", "fixed"} {
		withChild := absposWidthCase(t,
			`<div style="display:flex;width:100%"><div style="position:relative">A`+
				`<div style="position:`+position+`;width:540px">X</div></div><div>B</div></div>`)
		plain := absposWidthCase(t,
			`<div style="display:flex;width:100%"><div style="position:relative">A</div><div>B</div></div>`)
		if !flexNear(withChild, plain) {
			t.Errorf("%s: B x = %v with child, %v without; the child must not widen the item", position, withChild, plain)
		}
		if withChild > 100 {
			t.Errorf("%s: B x = %v, want the width of the text A", position, withChild)
		}
	}
}

func TestFloatShrinkToFitIgnoresAbsoluteChild(t *testing.T) {
	for _, position := range []string{"absolute", "fixed"} {
		withChild := absposWidthCase(t,
			`<div style="float:left;position:relative">A<div style="position:`+position+`;width:540px">X</div></div>`+
				`<div style="float:left">B</div>`)
		plain := absposWidthCase(t,
			`<div style="float:left">A</div><div style="float:left">B</div>`)
		if !flexNear(withChild, plain) {
			t.Errorf("%s: B x = %v with child, %v without", position, withChild, plain)
		}
	}
}

func TestInlineBlockWidthIgnoresAbsoluteChild(t *testing.T) {
	withChild := absposWidthCase(t,
		`<div><span style="display:inline-block;position:relative">A<span style="position:absolute;width:540px">X</span></span>`+
			`<span>B</span></div>`)
	plain := absposWidthCase(t,
		`<div><span style="display:inline-block">A</span><span>B</span></div>`)
	if !flexNear(withChild, plain) {
		t.Errorf("B x = %v with child, %v without", withChild, plain)
	}
}

func TestFlexItemWidthInFlowChildStillCounts(t *testing.T) {
	// Control: an in-flow child of the same width does widen the item.
	wide := absposWidthCase(t,
		`<div style="display:flex;width:100%"><div>A<div style="width:540px">X</div></div><div>B</div></div>`)
	plain := absposWidthCase(t,
		`<div style="display:flex;width:100%"><div>A</div><div>B</div></div>`)
	if wide < plain+100 {
		t.Errorf("B x = %v with in-flow child, %v without; in-flow content must still count", wide, plain)
	}
}

func TestFlexItemMinContentIgnoresAbsoluteChild(t *testing.T) {
	// In a narrow container the item shrinks to its min-content; a long
	// unbreakable word inside an abspos child must not raise that floor.
	long := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	withChild := absposWidthCase(t,
		`<div style="display:flex;width:120px"><div style="position:relative">AA`+
			`<div style="position:absolute">`+long+`</div></div><div>B</div></div>`)
	plain := absposWidthCase(t,
		`<div style="display:flex;width:120px"><div>AA</div><div>B</div></div>`)
	if !flexNear(withChild, plain) {
		t.Errorf("B x = %v with abspos child, %v without; the abspos word must not raise min-content", withChild, plain)
	}
}

func TestAbsoluteContainerSizesToOwnContent(t *testing.T) {
	// The abspos element itself is still measured by its own in-flow
	// content: right:0 puts its right edge at the page edge, so the
	// text starts one content-width earlier.
	pages := run(t, `<body style="margin:0"><div style="position:absolute;right:0">HELLO</div></body>`)
	x := textPos(pages[0])["HELLO"][0]
	if x < 500 || x > 595 {
		t.Errorf("HELLO x = %v, want near the right edge (page is 595pt wide)", x)
	}
}
