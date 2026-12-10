package layout

import "testing"

func TestTableAnonymousRowDirectCells(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div id="t" style="display:table">`+
		` <div id="c1" style="display:table-cell">First cell</div>`+
		` <div id="c2" style="display:table-cell">Second cell</div>`+
		`</div>`+
		`<p id="after">Following paragraph</p>`+
		`</body>`)
	for _, id := range []string{"t", "c1", "c2", "after"} {
		if _, ok := g[id]; !ok {
			t.Fatalf("no box for #%s: %+v", id, g)
		}
	}
	tbl, c1, c2, after := g["t"], g["c1"], g["c2"], g["after"]
	if !(c2.X > c1.X) {
		t.Errorf("expected c2.X > c1.X (side by side), got c1.X=%v c2.X=%v", c1.X, c2.X)
	}
	if !(tbl.Height > 0) {
		t.Errorf("expected table height > 0, got %v", tbl.Height)
	}
	if after.Y < tbl.Y+tbl.Height-0.01 {
		t.Errorf("expected after.Y (%v) >= table bottom (%v)", after.Y, tbl.Y+tbl.Height)
	}
}

func TestTableAnonymousRowInRowGroup(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div id="t" style="display:table">`+
		`<div id="rg" style="display:table-row-group">`+
		` <div id="c1" style="display:table-cell">First cell</div>`+
		` <div id="c2" style="display:table-cell">Second cell</div>`+
		`</div>`+
		`</div></body>`)
	for _, id := range []string{"t", "rg", "c1", "c2"} {
		if _, ok := g[id]; !ok {
			t.Fatalf("no box for #%s: %+v", id, g)
		}
	}
	rg, c1, c2 := g["rg"], g["c1"], g["c2"]
	if !(c2.X > c1.X) {
		t.Errorf("expected c2.X > c1.X (side by side), got c1.X=%v c2.X=%v", c1.X, c2.X)
	}
	if !(rg.Height > 0) {
		t.Errorf("expected row-group height > 0, got %v", rg.Height)
	}
}

func TestTableMixedExplicitAndAnonymousRows(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div id="t" style="display:table">`+
		`<div id="r1" style="display:table-row"><div id="c1" style="display:table-cell">Row 1</div></div>`+
		`<div id="c2" style="display:table-cell">Anon row</div>`+
		`</div></body>`)
	for _, id := range []string{"t", "r1", "c1", "c2"} {
		if _, ok := g[id]; !ok {
			t.Fatalf("no box for #%s: %+v", id, g)
		}
	}
	c1, c2 := g["c1"], g["c2"]
	if !(c2.Y > c1.Y) {
		t.Errorf("expected anonymous row cell c2.Y (%v) > explicit row cell c1.Y (%v)", c2.Y, c1.Y)
	}
}

func TestFloatTableWithOrdinaryChildren(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<figure id="figure" style="display:table;float:right;width:150pt;margin:0">`+
		`<div id="image" style="height:80pt">image</div><figcaption id="caption">caption</figcaption></figure>`+
		`<div id="sidebar" style="float:right;clear:right;width:150pt;height:20pt">sidebar</div>`+
		`<p>Text beside the figures</p></body>`)
	for _, id := range []string{"figure", "image", "caption", "sidebar"} {
		if _, ok := g[id]; !ok {
			t.Fatalf("no box for #%s: %+v", id, g)
		}
	}
	if g["caption"].Y < g["image"].Y+g["image"].Height-0.01 {
		t.Errorf("caption overlaps image: %+v", g)
	}
	if g["sidebar"].Y < g["figure"].Y+g["figure"].Height-0.01 {
		t.Errorf("sidebar does not clear figure: %+v", g)
	}
}
