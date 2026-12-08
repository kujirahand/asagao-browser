package layout

import "testing"

// A last child's bottom margin escapes an auto-height parent (CSS 2.2
// §8.3.1) instead of being counted in the parent's height (Issue #531).
func TestMarginCollapseLastChildBody(t *testing.T) {
	g := tableBoxes(t, `<body id="b" style="margin:0">`+
		`<div id="c" style="height:50px;margin-bottom:16px"></div></body>`)
	boxNear(t, "body height", g["b"].Height, px(50))
	boxNear(t, "child height", g["c"].Height, px(50))
}

// The escaped margin merges with the parent's own bottom margin: the gap to
// the next sibling is max(10, 16), not 26.
func TestMarginCollapseParentChildGap(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div id="p" style="margin-bottom:10px"><div style="height:50px;margin-bottom:16px"></div></div>`+
		`<div id="n" style="height:5px"></div></body>`)
	boxNear(t, "parent height", g["p"].Height, px(50))
	boxNear(t, "next y", g["n"].Y, px(66))
}

// Bottom padding or a specified height keeps the child's margin inside.
func TestMarginCollapseBlockedByPaddingAndHeight(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div id="pad" style="padding-bottom:1px"><div style="height:50px;margin-bottom:16px"></div></div>`+
		`<div id="h" style="height:80px"><div style="height:50px;margin-bottom:16px"></div></div></body>`)
	boxNear(t, "padded parent height", g["pad"].Height, px(67))
	boxNear(t, "fixed height", g["h"].Height, px(80))
}

// Whitespace after the last child (the newline real documents have
// before </body>) generates no line box and must not stop the collapse.
func TestMarginCollapseTrailingWhitespace(t *testing.T) {
	g := tableBoxes(t, "<body id=\"b\" style=\"margin:0\">\n"+
		"<div style=\"height:50px;margin-bottom:16px\"></div>\n</body>")
	boxNear(t, "body height", g["b"].Height, px(50))
}

// Real inline content after the last block child keeps the margin
// inside the parent: a text line, or an inline element (even a bordered
// span holding only a space, which still generates a box).
func TestMarginCollapseBlockedByTrailingInline(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div id="t"><div style="height:50px;margin-bottom:16px"></div>text</div>`+
		`<div id="s"><div style="height:50px;margin-bottom:16px"></div><span style="border:1px solid"> </span></div>`+
		`</body>`)
	if g["t"].Height <= px(66) {
		t.Errorf("text parent height = %v, want over %v (margin plus a line)", g["t"].Height, px(66))
	}
	// The span keeps the margin inside (no collapse to 50). Chrome also
	// gives the bordered span a line box (parent 84); asagao currently
	// generates no line for it, a separate inline-layout difference, so
	// only the non-collapse is asserted here.
	if g["s"].Height < px(66)-0.5 {
		t.Errorf("span parent height = %v, want at least %v (margin kept inside)", g["s"].Height, px(66))
	}
}

// Out-of-flow content after the last block child does not stop the
// collapse: a trailing float or absolutely positioned box leaves the
// last in-flow child's margin as the one that escapes.
func TestMarginCollapseTrailingOutOfFlow(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div id="f"><div style="height:50px;margin-bottom:16px"></div><div style="float:left;width:10px;height:10px"></div></div>`+
		`<div id="a"><div style="height:50px;margin-bottom:16px"></div><div style="position:absolute;width:10px;height:10px"></div></div>`+
		`</body>`)
	boxNear(t, "float parent height", g["f"].Height, px(50))
	boxNear(t, "absolute parent height", g["a"].Height, px(50))
}

// A grandchild's margin passes through child and parent in turn.
func TestMarginCollapseNested(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div id="p"><div id="c"><div style="height:50px;margin-bottom:16px"></div></div></div>`+
		`<div id="n" style="height:5px"></div></body>`)
	boxNear(t, "parent height", g["p"].Height, px(50))
	boxNear(t, "child height", g["c"].Height, px(50))
	boxNear(t, "next y", g["n"].Y, px(66))
}
