package querycmd

// The box field is the element's border box from the layout's geometry pass
// (Issue #528), not the union of the drawing items it produced. These tests
// use the query command as the probe, like coverage_test.go.

import "testing"

func TestBoxIsBorderBoxNotContentUnion(t *testing.T) {
	// The text is one glyph, far smaller than the 100x50 CSS px box.
	page := `<html><body style="margin:0"><div id="d" style="width:100px;height:50px">A</div></body></html>`
	b := mustBox(t, one(t, page, "#d"))
	near(t, "width", b.Width, 100*0.75, 0.5)
	near(t, "height", b.Height, 50*0.75, 0.5)
	if b.Page != 0 {
		t.Errorf("page = %d, want 0 (continuous layout)", b.Page)
	}
}

func TestBoxIncludesPaddingAndBorder(t *testing.T) {
	page := `<html><body style="margin:0"><div id="d" style="width:100px;padding:10px;border:5px solid #000">A</div></body></html>`
	b := mustBox(t, one(t, page, "#d"))
	near(t, "border-box width", b.Width, (100+2*10+2*5)*0.75, 0.5)
}

func TestBoxOnContainers(t *testing.T) {
	// Elements with no drawing item of their own still get a box.
	page := `<html><head><title>t</title></head><body>
<div id="plain" style="width:200px;padding:10px"><p>text</p></div>
<div id="flex" style="display:flex;width:300px;height:40px"><div>a</div><div>b</div></div>
</body></html>`
	for _, sel := range []string{"html", "body", "#plain", "#flex"} {
		b := mustBox(t, one(t, page, sel))
		if b.Width <= 0 || b.Height <= 0 {
			t.Errorf("%s box = %+v, want a non-empty box", sel, b)
		}
	}
	// The sizes are the containers' own border boxes, not the union of
	// their children's drawing items (the children are far smaller).
	plain := mustBox(t, one(t, page, "#plain"))
	near(t, "plain border-box width", plain.Width, (200+2*10)*0.75, 0.5)
	flexBox := mustBox(t, one(t, page, "#flex"))
	near(t, "flex border-box width", flexBox.Width, 300*0.75, 0.5)
	near(t, "flex border-box height", flexBox.Height, 40*0.75, 0.5)
	body := mustBox(t, one(t, page, "body"))
	flex := mustBox(t, one(t, page, "#flex"))
	if flex.Y < body.Y || flex.Y+flex.Height > body.Y+body.Height+0.01 {
		t.Errorf("flex %+v not inside body %+v", flex, body)
	}
}

func TestBoxOnTableElements(t *testing.T) {
	page := `<html><body><table id="t"><tbody id="tb"><tr id="r"><td id="c">x</td><td>y</td></tr></tbody></table></body></html>`
	for _, sel := range []string{"#t", "#tb", "#r", "#c"} {
		b := mustBox(t, one(t, page, sel))
		if b.Width <= 0 || b.Height <= 0 {
			t.Errorf("%s box = %+v, want a non-empty box", sel, b)
		}
	}
	table := mustBox(t, one(t, page, "#t"))
	cell := mustBox(t, one(t, page, "#c"))
	if cell.X < table.X-0.01 || cell.X+cell.Width > table.X+table.Width+0.01 {
		t.Errorf("cell %+v not inside table %+v", cell, table)
	}
}

func TestBoxOnTableElementsHasCellSize(t *testing.T) {
	// A one-glyph cell with a specified size: the text union would be about
	// 9x16 px, so matching the specified size proves the cell's own border box.
	page := `<html><body style="margin:0"><table id="t" style="border-spacing:0"><tbody id="tb"><tr id="r">` +
		`<td id="c" style="width:80px;height:30px;padding:0;border:2px solid #000">x</td>` +
		`<td id="d" style="width:40px;padding:0">y</td></tr></tbody></table></body></html>`
	c := mustBox(t, one(t, page, "#c"))
	near(t, "td width", c.Width, (80+2*2)*0.75, 0.5)
	if c.Height < 30*0.75-0.5 {
		t.Errorf("td height = %.2f, want at least the specified 30px (%.2f)", c.Height, 30*0.75)
	}
	d := mustBox(t, one(t, page, "#d"))
	near(t, "second td width", d.Width, 40*0.75, 0.5)
	near(t, "second td x", d.X, c.X+c.Width, 0.5)

	r := mustBox(t, one(t, page, "#r"))
	tb := mustBox(t, one(t, page, "#tb"))
	table := mustBox(t, one(t, page, "#t"))
	near(t, "tr width", r.Width, c.Width+d.Width, 0.5)
	near(t, "tr height", r.Height, c.Height, 0.5)
	near(t, "tbody width", tb.Width, r.Width, 0.5)
	near(t, "tbody height", tb.Height, r.Height, 0.5)
	near(t, "table width", table.Width, r.Width, 0.5)
	near(t, "table height", table.Height, r.Height, 0.5)
}

func TestBoxInlineFallsBackToContent(t *testing.T) {
	// Inline elements have no border box in the geometry pass; they keep the
	// box of their text.
	page := `<html><body><p>lead <span id="s">word</span></p></body></html>`
	if b := mustBox(t, one(t, page, "#s")); b.Width <= 0 {
		t.Errorf("inline box = %+v", b)
	}
}
