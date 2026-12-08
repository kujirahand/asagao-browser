package layout

import "testing"

// Page width in pt used by tableBoxes (A4); body margin is 0 in these tests.
const inlineFlexPageW = 595.28

// A normal-flow inline-flex container shrinks to its content instead of
// filling the containing block (Issue #602).
func TestInlineFlexFlowShrinkToFit(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div>`+
		`<label id="f" style="display:inline-flex">日本語</label></div></body>`)
	w := g["f"].Width
	if w <= 0 || w >= inlineFlexPageW/2 {
		t.Errorf("inline-flex width = %v, want content width well below %v", w, inlineFlexPageW)
	}
}

func TestInlineFlexFlowMaxWidthNotFilled(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div>`+
		`<label id="f" style="display:inline-flex;max-width:28rem">日本語</label></div></body>`)
	w := g["f"].Width
	if w <= 0 || w >= 336-1 {
		t.Errorf("inline-flex width = %v, want content width below max-width 336pt", w)
	}
}

func TestInlineFlexFlowPaddingIncluded(t *testing.T) {
	plain := tableBoxes(t, `<body style="margin:0"><div>`+
		`<label id="f" style="display:inline-flex">日本語</label></div></body>`)["f"].Width
	padded := tableBoxes(t, `<body style="margin:0"><div>`+
		`<label id="f" style="display:inline-flex;padding:0 10pt">日本語</label></div></body>`)["f"].Width
	boxNear(t, "padded width", padded, plain+20)
}

func TestInlineFlexFlowMinWidthClamp(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div>`+
		`<label id="f" style="display:inline-flex;min-width:200pt">日本語</label></div></body>`)
	boxNear(t, "min-width clamp", g["f"].Width, 200)
}

func TestInlineFlexFlowInTextLine(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><p>text `+
		`<span id="f" style="display:inline-flex"><b>日本語</b></span> tail</p></body>`)
	w := g["f"].Width
	if w <= 0 || w >= inlineFlexPageW/2 {
		t.Errorf("inline-flex in text width = %v, want content width well below %v", w, inlineFlexPageW)
	}
}

func TestInlineFlexFlowExplicitWidth(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div>`+
		`<label id="f" style="display:inline-flex;width:150pt">日本語</label></div></body>`)
	boxNear(t, "explicit width", g["f"].Width, 150)
}

// An empty inline-block icon with an explicit width is a flex item whose
// width counts toward the container's shrink-to-fit width (Issue #602).
func TestInlineFlexFlowIconOnlyItemWidth(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div>`+
		`<label id="f" style="display:inline-flex;padding:0 11pt;border:1pt solid">`+
		`<span style="display:inline-block;width:16pt;height:16pt"></span>`+
		`<span style="position:absolute;width:1pt">(hidden)</span></label></div></body>`)
	boxNear(t, "icon-only inline-flex width", g["f"].Width, 16+22+2)
}

// The flex layout of the children survives: gap separates the items.
func TestInlineFlexFlowKeepsGap(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div>`+
		`<label id="f" style="display:inline-flex;gap:20pt"><span id="a">A</span><span id="b">B</span></label></div></body>`)
	f, a, b := g["f"], g["a"], g["b"]
	if f.Width >= inlineFlexPageW/2 {
		t.Errorf("container width = %v, want shrink-to-fit", f.Width)
	}
	if gap := b.X - (a.X + a.Width); gap < 19.4 || gap > 20.6 {
		t.Errorf("gap between items = %v, want 20", gap)
	}
}

// The shrink width is the max-content width, not the min-content (longest
// word) width: a multi-word label fits on one line.
func TestInlineFlexFlowMaxContentNotMinContent(t *testing.T) {
	full := tableBoxes(t, `<body style="margin:0"><div>`+
		`<label id="f" style="display:inline-flex">one two three four</label></div></body>`)["f"].Width
	word := tableBoxes(t, `<body style="margin:0"><div>`+
		`<label id="f" style="display:inline-flex">one</label></div></body>`)["f"].Width
	if full < 3*word {
		t.Errorf("multi-word inline-flex width = %v, want max-content (>= 3x the one-word width %v)", full, word)
	}
}
