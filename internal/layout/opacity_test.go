package layout

import "testing"

func TestOpacityZeroVariants(t *testing.T) {
	pages := run(t, `<body><p style="opacity:0%">percent</p><ul><li style="opacity:0">item</li></ul>`+
		`<p style="opacity:0;animation:fade 1s forwards">faded</p></body>`)
	got := textPos(pages[0])
	for _, s := range []string{"percent", "item", "•"} {
		if _, ok := got[s]; ok {
			t.Errorf("%q was painted", s)
		}
	}
	if rects := allRects(pages); len(rects) != 0 {
		t.Errorf("transparent list marker was painted: %+v", rects)
	}
	if _, ok := got["faded"]; !ok {
		t.Error("animated element must stay visible")
	}
}

func TestEmptyTableShrinksToFit(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><table id="empty" style="border:1pt solid red"></table>`+
		`<div id="center" style="display:table;margin:0 auto"><div style="width:60pt;height:10pt"></div></div>`+
		`<div id="sized" style="display:table;width:90pt;padding:5pt"><div style="height:10pt"></div></div></body>`)
	if w := g["empty"].Width; w > 2.01 {
		t.Errorf("empty table width = %v, want only its borders", w)
	}
	if c := g["center"]; c.Width != 60 || c.X <= 0 {
		t.Errorf("auto table = %+v, want a centered 60pt box", c)
	}
	if w := g["sized"].Width; w != 90 {
		t.Errorf("sized table width = %v, want 90 including padding", w)
	}
}

func TestInlineImageBorderBox(t *testing.T) {
	uri := testPNGDataURI(t, 200, 200)
	pages := run(t, `<body style="margin:0"><div><img src="`+uri+`" style="box-sizing:border-box;width:100pt;padding:10pt;border:5pt solid red"></div></body>`)
	images := imageItems(pages)
	if len(images) != 1 || !bgNear(images[0].W, 70) || !bgNear(images[0].H, 70) {
		t.Fatalf("image = %+v, want a 70pt bitmap inside a 100pt border box", images)
	}
}
