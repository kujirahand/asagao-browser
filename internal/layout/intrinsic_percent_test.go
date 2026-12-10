package layout

import "testing"

const percentIconSVG = `<svg style="width:100%;height:100%" width="14" height="14" viewBox="0 0 14 14"><path d="M0 0h14v14H0z"/></svg>`

// Issue #438: a percentage-sized inline SVG inside a floated shrink-to-fit
// container must contribute its intrinsic size during max-content measurement
// rather than resolving 100% against the containing block.
func TestIntrinsicPercentSVGFloated(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div style="width:460pt">`+
		`<div id="f" style="float:left"><span>`+percentIconSVG+`</span> tooling-recommendation</div>`+
		`</div></body>`)
	f, ok := g["f"]
	if !ok {
		t.Fatalf("no box for #f: %+v", g)
	}
	if f.Width <= 0 || f.Width >= 200 {
		t.Errorf("f.Width = %v, want > 0 and < 200 (shrink-to-fit, not 460pt container)", f.Width)
	}
}

// Same percentage-sized SVG inside an atomic shrink-to-fit inline-block
// (wrapped in a block child because inlineBlockAtomic requires one).
func TestIntrinsicPercentSVGInlineBlock(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div style="width:460pt">`+
		`<div id="ib" style="display:inline-block"><div><span>`+percentIconSVG+`</span> tooling-recommendation</div></div>`+
		`</div></body>`)
	ib, ok := g["ib"]
	if !ok {
		t.Fatalf("no box for #ib: %+v", g)
	}
	if ib.Width <= 0 || ib.Width >= 200 {
		t.Errorf("ib.Width = %v, want > 0 and < 200 (shrink-to-fit, not 460pt container)", ib.Width)
	}
}

// A flex item whose content is an inline run is measured through
// inlineWidths directly (no contentWidths on the path), so the same
// intrinsic treatment must apply there too.
func TestIntrinsicPercentSVGFlexItem(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div style="display:flex;width:460pt">`+
		`<div id="it"><span>`+percentIconSVG+`</span> tooling-recommendation</div>`+
		`</div></body>`)
	it, ok := g["it"]
	if !ok {
		t.Fatalf("no box for #it: %+v", g)
	}
	if it.Width <= 0 || it.Width >= 200 {
		t.Errorf("it.Width = %v, want > 0 and < 200 (flex basis at max-content, not 460pt container)", it.Width)
	}
}

// Outside intrinsic measurement, percentage sizes on an inline SVG still
// resolve against the final containing block width.
func TestPercentSVGFinalLayoutResolves(t *testing.T) {
	items := imageItems(run(t, `<body style="margin:0"><div style="width:200pt">`+percentIconSVG+`</div></body>`))
	if len(items) != 1 {
		t.Fatalf("got %d image items, want 1", len(items))
	}
	boxNear(t, "svg width", items[0].W, 200)
}

// A percentage-sized <img> inside a floated shrink-to-fit container uses its
// intrinsic width (40px * 0.75 = 30pt) instead of 50% of the 460pt container.
func TestIntrinsicPercentImgShrinkToFit(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div style="width:460pt">`+
		`<div id="f" style="float:left"><img src="`+svgDataURI(svgRect)+`" style="width:50%"></div>`+
		`</div></body>`)
	f, ok := g["f"]
	if !ok {
		t.Fatalf("no box for #f: %+v", g)
	}
	boxNear(t, "f.Width", f.Width, 30)
}
