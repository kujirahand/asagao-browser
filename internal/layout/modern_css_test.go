package layout

import "testing"

func TestTransparentControlKeepsHitTarget(t *testing.T) {
	pages := run(t, `<body style="margin:0"><input type="checkbox" checked style="opacity:0;width:40pt;height:30pt"><p>Visible</p></body>`)
	if len(pages[0].Controls) != 1 {
		t.Fatalf("transparent control must remain interactive: %+v", pages[0].Controls)
	}
	if rects := allRects(pages); len(rects) != 0 {
		t.Errorf("transparent control painted rectangles: %+v", rects)
	}
	if _, ok := textPos(pages[0])["Visible"]; !ok {
		t.Error("visible sibling was not painted")
	}
}

func TestTransparentBoxKeepsGeometryButDoesNotPaintBorders(t *testing.T) {
	src := `<body style="margin:0"><div id="box" style="opacity:0;border:3pt solid red;width:40pt;height:30pt"><span>hidden</span></div><p>Visible</p></body>`
	pages := run(t, src)
	if rects := allRects(pages); len(rects) != 0 {
		t.Errorf("transparent box painted borders: %+v", rects)
	}
	if _, ok := textPos(pages[0])["hidden"]; ok {
		t.Error("transparent box painted its text")
	}
	if _, ok := tableBoxes(t, src)["box"]; !ok {
		t.Error("transparent box lost its geometry")
	}
}

// Tests for the CSS that application pages (GitHub and the like) rely
// on: blocks inside inline wrappers, visibility, empty clip-path,
// min-width / max-width / box-sizing, auto-margin centering, logical
// properties and flex-flow.

func TestBlockInsideInlineKeepsFlex(t *testing.T) {
	// A flex container inside a custom element (display: inline) keeps
	// its row instead of being flattened into inline text.
	pages := run(t, `<body style="margin:0"><x-app><div style="display:flex">`+
		`<div style="width:100px">A</div><div style="width:100px">B</div></div></x-app></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["B"][0], 75) || pos["A"][1] != pos["B"][1] {
		t.Errorf("flex inside inline: A=%v B=%v, want one row with B at x=75", pos["A"], pos["B"])
	}
}

func TestInlineBlockWrapperKeepsFlexRow(t *testing.T) {
	// A flex container inside an inline-block wrapper keeps its row.
	pages := run(t, `<body style="margin:0"><div style="display:inline-block;min-width:100%">`+
		`<div style="display:flex"><div style="width:100px">A</div><div>B</div></div></div></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["B"][0], 75) || pos["A"][1] != pos["B"][1] {
		t.Errorf("flex inside inline-block: A=%v B=%v, want one row with B at x=75", pos["A"], pos["B"])
	}
}

func TestInlineBlockWrapperStacksBlocks(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:inline-block">`+
		`<div>A</div><div>B</div></div></body>`)
	pos := textPos(pages[0])
	if !(pos["B"][1] > pos["A"][1]) || !flexNear(pos["B"][0], pos["A"][0]) {
		t.Errorf("blocks inside inline-block: A=%v B=%v, want B below A", pos["A"], pos["B"])
	}
}

func TestInlineBlockWithInlineContentStaysInline(t *testing.T) {
	// Inline-only content is not promoted: the badges stay on the line.
	pages := run(t, `<body style="margin:0"><p style="margin:0">X <span style="display:inline-block">A</span> `+
		`<span style="display:inline-block">B</span></p></body>`)
	pos := textPos(pages[0])
	// A promoted box would start a line of its own at x=0; instead A
	// follows X on the same line and B follows A. (The y of text inside
	// an inline box is offset from the surrounding text's y in this
	// engine, so the line is judged by x and by A and B sharing a y.)
	if !(pos["A"][0] > pos["X"][0]) || !(pos["B"][0] > pos["A"][0]) || pos["A"][1] != pos["B"][1] {
		t.Errorf("inline-block with text: X=%v A=%v B=%v, want one line", pos["X"], pos["A"], pos["B"])
	}
}

func TestBlockInsideInlineSplitsLines(t *testing.T) {
	// Text around a block inside a span goes on lines of its own.
	pages := run(t, `<body style="margin:0"><span>before<div>middle</div>after</span></body>`)
	pos := textPos(pages[0])
	if !(pos["before"][1] < pos["middle"][1] && pos["middle"][1] < pos["after"][1]) {
		t.Errorf("block in inline: y = %v %v %v, want increasing", pos["before"][1], pos["middle"][1], pos["after"][1])
	}
}

func TestVisibilityHidden(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="visibility:hidden">HIDDEN<span style="visibility:visible">SHOWN</span></div><div>AFTER</div>`+
		`<div style="position:absolute;top:0;visibility:hidden">POPUP</div></body>`)
	pos := textPos(pages[0])
	if _, ok := pos["HIDDEN"]; ok {
		t.Error("visibility:hidden text was drawn")
	}
	if _, ok := pos["POPUP"]; ok {
		t.Error("hidden absolute box was drawn")
	}
	if _, ok := pos["SHOWN"]; !ok {
		t.Error("visibility:visible descendant was not drawn")
	}
	if pos["AFTER"][1] <= 0 {
		t.Errorf("hidden box gave up its space: AFTER y = %v", pos["AFTER"][1])
	}
}

func TestEmptyClipPathHides(t *testing.T) {
	for _, cp := range []string{"inset(50%)", "rect(0 0 0 0)", "circle(0)"} {
		pages := run(t, `<body><h2 style="position:absolute;width:1px;height:1px;overflow:hidden;clip-path:`+cp+`">SRONLY</h2>`+
			`<p style="clip-path:`+cp+`">CLIPPED <b>BOLD</b></p><p>VISIBLE</p></body>`)
		pos := textPos(pages[0])
		for _, s := range []string{"SRONLY", "CLIPPED", "BOLD"} {
			if _, ok := pos[s]; ok {
				t.Errorf("clip-path:%s: %s was drawn", cp, s)
			}
		}
		if _, ok := pos["VISIBLE"]; !ok {
			t.Errorf("clip-path:%s: unclipped text missing", cp)
		}
	}
}

func TestMaxWidthAndAutoMarginsCenter(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="width:400px"><div style="max-width:200px;margin:0 auto">C</div></div></body>`)
	pos := textPos(pages[0])
	// 300pt container, 150pt box centered: starts at 75pt.
	if !flexNear(pos["C"][0], 75) {
		t.Errorf("centered max-width box x = %v, want 75", pos["C"][0])
	}
}

func TestMinWidthWins(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;width:200px">`+
		`<div style="width:100px;min-width:120px">A</div><div style="width:100%;min-width:0">B</div></div></body>`)
	pos := textPos(pages[0])
	// A keeps its 90pt minimum; B shrinks into the rest.
	if !flexNear(pos["B"][0], 90) {
		t.Errorf("B x = %v, want 90 (A held at min-width 120px)", pos["B"][0])
	}
}

func TestBoxSizingBorderBox(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex">`+
		`<div style="box-sizing:border-box;width:100px;padding:0 20px">A</div><div>B</div></div></body>`)
	pos := textPos(pages[0])
	// The 75pt border box includes the padding, so B starts at 75pt.
	if !flexNear(pos["B"][0], 75) || !flexNear(pos["A"][0], 15) {
		t.Errorf("border-box: A=%v B=%v, want 15 / 75", pos["A"][0], pos["B"][0])
	}
}

func TestFlexFlowAndLogicalProperties(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="display:flex;flex-flow:column">`+
		`<div style="padding-inline:40px 0">A</div><div style="margin-block-start:20px">B</div></div></body>`)
	pos := textPos(pages[0])
	if !flexNear(pos["A"][0], 30) {
		t.Errorf("padding-inline start: A x = %v, want 30", pos["A"][0])
	}
	if !(pos["B"][1] > pos["A"][1]+15) || !flexNear(pos["B"][0], 0) {
		t.Errorf("flex-flow column / margin-block-start: A=%v B=%v", pos["A"], pos["B"])
	}
}
