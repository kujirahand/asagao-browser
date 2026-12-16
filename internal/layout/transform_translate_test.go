package layout

import (
	"testing"
)

// Issue #832: on mainichi.jp the thumbnails that are cut to a thin strip
// (featurelist / toprelatedservice) and the header logo all center an
// absolutely positioned box with transform: translate(-50%, -50%) (or
// translate(0, -50%)). transform was not implemented at all, so the
// boxes stayed at their left/top 50% position and were clipped by the
// overflow:hidden container. These tests pin the translate-only
// transform support: a transform made solely of translate functions
// shifts the box by lengths, or by percentages of its own border box.

// The featurelist pattern: an <img> absolutely positioned at
// left:50%/top:50% inside a fixed-height relative container, sized to
// the container, then centered by translate(-50%, -50%). It must end
// up exactly filling the container.
func TestTransformTranslateCentersAbsoluteImage832(t *testing.T) {
	uri := testPNGDataURI(t, 300, 90)
	src := `<body style="margin:0"><div style="position:relative;width:300px;height:58px;overflow:hidden">` +
		`<img src="` + uri + `" style="position:absolute;left:50%;top:50%;width:100%;height:100%;transform:translate(-50%,-50%)">` +
		`</div>`
	items := imageItems(run(t, src))
	if len(items) != 1 {
		t.Fatalf("got %d image items, want 1", len(items))
	}
	it := items[0]
	nearPt(t, "x", it.X, 0)
	nearPt(t, "y", it.Y, 0)
	nearPt(t, "w", it.W, 225)  // 300px
	nearPt(t, "h", it.H, 43.5) // 58px
}

// The toprelatedservice pattern: img at left:0/top:50% with
// width:100% and auto height, centered vertically by
// translate(0, -50%).
func TestTransformTranslateYAbsoluteImage832(t *testing.T) {
	uri := testPNGDataURI(t, 300, 90)
	src := `<body style="margin:0"><div style="position:relative;width:64px;height:64px;overflow:hidden">` +
		`<img src="` + uri + `" style="position:absolute;left:0;top:50%;width:100%;transform:translate(0,-50%)">` +
		`</div>`
	items := imageItems(run(t, src))
	if len(items) != 1 {
		t.Fatalf("got %d image items, want 1", len(items))
	}
	it := items[0]
	// Container is 48x48pt. Image: 48 wide, 48*90/300 = 14.4 high.
	// top:50% puts its top at 24; translateY(-50%) lifts it by 7.2.
	nearPt(t, "x", it.X, 0)
	nearPt(t, "y", it.Y, 16.8)
	nearPt(t, "w", it.W, 48)
	nearPt(t, "h", it.H, 14.4)
}

// An in-flow block with a pure translate moves by the given lengths;
// percentages refer to its own border box.
func TestTransformTranslateInFlowBlock832(t *testing.T) {
	mk := func(style string) []TextItem {
		return textItems(run(t, `<body style="margin:0"><div style="width:200px;height:40px;`+style+`">Hi</div>`))
	}
	base := mk("")
	if len(base) != 1 {
		t.Fatalf("base: got %d text items, want 1", len(base))
	}
	moved := mk("transform:translate(10px,20px)")
	if len(moved) != 1 {
		t.Fatalf("moved: got %d text items, want 1", len(moved))
	}
	nearPt(t, "dx px", moved[0].X-base[0].X, 7.5) // 10px
	nearPt(t, "dy px", moved[0].Y-base[0].Y, 15)  // 20px
	pct := mk("transform:translateX(50%)")
	if len(pct) != 1 {
		t.Fatalf("pct: got %d text items, want 1", len(pct))
	}
	nearPt(t, "dx pct", pct[0].X-base[0].X, 75) // 50% of 200px = 100px
	// translateY percentage refers to the box height (40px).
	pcty := mk("transform:translateY(50%)")
	if len(pcty) != 1 {
		t.Fatalf("pcty: got %d text items, want 1", len(pcty))
	}
	nearPt(t, "dy pct", pcty[0].Y-base[0].Y, 15) // 50% of 40px = 20px
}

// A transform containing non-translate functions is out of scope and
// must keep the old behaviour (no shift at all), never a partial one.
func TestTransformRotateNotApplied832(t *testing.T) {
	mk := func(style string) []TextItem {
		return textItems(run(t, `<body style="margin:0"><div style="width:200px;height:40px;`+style+`">Hi</div>`))
	}
	base := mk("")
	rot := mk("transform:rotate(180deg)")
	if len(base) != 1 || len(rot) != 1 {
		t.Fatalf("got base=%d rot=%d text items, want 1/1", len(base), len(rot))
	}
	nearPt(t, "rotate x", rot[0].X, base[0].X)
	nearPt(t, "rotate y", rot[0].Y, base[0].Y)
	// Mixed translate+rotate is likewise left unapplied for now.
	mixed := mk("transform:translate(10px,20px) rotate(45deg)")
	if len(mixed) != 1 {
		t.Fatalf("mixed: got %d text items, want 1", len(mixed))
	}
	nearPt(t, "mixed x", mixed[0].X, base[0].X)
	nearPt(t, "mixed y", mixed[0].Y, base[0].Y)
}

// translate3d (z ignored) and a list of separate translateX/translateY
// functions both resolve to the same shift.
func TestTransformTranslate3dAndList832(t *testing.T) {
	uri := testPNGDataURI(t, 300, 90)
	mk := func(tr string) []ImageItem {
		src := `<body style="margin:0"><div style="position:relative;width:300px;height:58px;overflow:hidden">` +
			`<img src="` + uri + `" style="position:absolute;left:50%;top:50%;width:100%;height:100%;transform:` + tr + `">` +
			`</div>`
		return imageItems(run(t, src))
	}
	for _, tr := range []string{"translate3d(-50%,-50%,0)", "translateX(-50%) translateY(-50%)"} {
		items := mk(tr)
		if len(items) != 1 {
			t.Fatalf("%s: got %d image items, want 1", tr, len(items))
		}
		nearPt(t, tr+" X", items[0].X, 0)
		nearPt(t, tr+" Y", items[0].Y, 0)
	}
}

// A transform moves only the box's own drawing: the following sibling
// keeps its flow position.
func TestTransformDoesNotMoveSiblings832(t *testing.T) {
	uri := testPNGDataURI(t, 300, 90)
	mk := func(tr string) []RectItem {
		src := `<body style="margin:0"><div style="width:100px;height:20px;background:#f00;transform:` + tr + `"></div>` +
			`<div style="width:100px;height:20px;background:#00f"></div>` +
			`<img src="` + uri + `" style="display:none">`
		var out []RectItem
		for _, p := range run(t, src) {
			for _, it := range p.Items {
				if r, ok := it.(RectItem); ok {
					out = append(out, r)
				}
			}
		}
		return out
	}
	base := mk("none")
	moved := mk("translate(0, 100px)")
	if len(base) != 2 || len(moved) != 2 {
		t.Fatalf("rects: base %d, moved %d, want 2 each", len(base), len(moved))
	}
	nearPt(t, "transformed box Y", moved[0].Y-base[0].Y, 75) // 100px
	nearPt(t, "sibling Y unchanged", moved[1].Y, base[1].Y)
}

// A transformed flex item that is a replaced element moves too: the
// flex path draws it without going through blockWH.
func TestTransformFlexReplacedItem832(t *testing.T) {
	uri := testPNGDataURI(t, 300, 90)
	src := `<body style="margin:0"><div style="display:flex">` +
		`<img src="` + uri + `" style="width:60px;height:20px;transform:translate(10px,5px)">` +
		`</div>`
	items := imageItems(run(t, src))
	if len(items) != 1 {
		t.Fatalf("got %d image items, want 1", len(items))
	}
	nearPt(t, "flex img X", items[0].X, 7.5)  // 10px
	nearPt(t, "flex img Y", items[0].Y, 3.75) // 5px
}

// With an auto height and its own background and border, an absolutely
// positioned image's box drawing must move with the picture: both
// resolve the percentage against the drawn border box.
func TestTransformAbsoluteImageBoxFollows832(t *testing.T) {
	uri := testPNGDataURI(t, 128, 128)
	src := `<body style="margin:0"><div style="position:relative;width:200px;height:200px">` +
		`<img src="` + uri + `" style="position:absolute;left:0;top:50%;width:64px;background:#00f;border:10px solid #0f0;transform:translate(0,-50%)">` +
		`</div>`
	pages := run(t, src)
	imgs := imageItems(pages)
	if len(imgs) != 1 {
		t.Fatalf("got %d image items, want 1", len(imgs))
	}
	var bg *RectItem
	for _, p := range pages {
		for _, it := range p.Items {
			if r, ok := it.(RectItem); ok && r.W > 60 {
				rr := r
				bg = &rr
			}
		}
	}
	if bg == nil {
		t.Fatal("no background rect for the image box")
	}
	// The background covers the border box: it starts one border
	// width (7.5pt) above the picture. (Its height still follows the
	// empty layout box — painting the background at the drawn height
	// of an auto-height positioned image is a pre-existing limitation
	// that exists without a transform too.)
	nearPt(t, "bg follows picture Y", bg.Y, imgs[0].Y-7.5)
}
