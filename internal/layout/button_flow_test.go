package layout

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #593: a <button> with in-flow block-level children stays a form
// control (inline, registered in Page.Controls), but its size comes from
// the layout of those children and they are drawn inside it. Buttons
// holding only text are unchanged.

// buttonLayout lays out src continuously and returns the controls and the
// border boxes of the elements with an id.
func buttonLayout(t *testing.T, src string) ([]Control, map[string]BoxGeometry) {
	t.Helper()
	// Two passes: Options.Boxes selects the geometry-only path, which
	// returns no pages, so controls come from a second, plain layout.
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	boxes := map[*dom.Node]BoxGeometry{}
	opt := Options{PageWidth: 595.28, PageHeight: 841.89, BaseDir: "../../testdata", Continuous: true, Boxes: boxes}
	if _, err := Layout(doc, css.ComputeStyles(doc, doc.StylesheetText), invoiceFonts(t), opt); err != nil {
		t.Fatal(err)
	}
	out := map[string]BoxGeometry{}
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		if id := n.Attr["id"]; id != "" {
			if g, ok := boxes[n]; ok {
				out[id] = g
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(dom.RootOf(doc.Body))
	doc2, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	opt2 := Options{PageWidth: 595.28, PageHeight: 841.89, BaseDir: "../../testdata", Continuous: true}
	pages, err := Layout(doc2, css.ComputeStyles(doc2, doc2.StylesheetText), invoiceFonts(t), opt2)
	if err != nil {
		t.Fatal(err)
	}
	return allControls(pages), out
}

func TestButtonKidsSizeFromChild(t *testing.T) {
	cs, g := buttonLayout(t, `<body style="margin:0"><button style="padding:0;border:0;margin:0">`+
		`<div id="c" style="display:inline-flex;height:40pt;padding:0 12pt;font-size:14pt">ABC</div></button></body>`)
	c, ok := g["c"]
	if !ok {
		t.Fatalf("child has no BoxGeometry: %+v", g)
	}
	if len(cs) != 1 || cs[0].Kind != "button" {
		t.Fatalf("Controls = %+v, want one button", cs)
	}
	boxNear(t, "child height", c.Height, 40)
	boxNear(t, "button width", cs[0].W, c.Width)
	boxNear(t, "button height", cs[0].H, 40)
	boxNear(t, "child x", c.X, cs[0].X)
	boxNear(t, "child y", c.Y, cs[0].Y)
}

func TestButtonKidsPaddingBorder(t *testing.T) {
	cs, g := buttonLayout(t, `<body style="margin:0"><button style="padding:3pt 5pt;border:2pt solid #000;margin:0">`+
		`<div id="c" style="height:40pt;width:30pt">x</div></button></body>`)
	c, ok := g["c"]
	if !ok || len(cs) != 1 {
		t.Fatalf("child box %v, controls %d", ok, len(cs))
	}
	boxNear(t, "button width", cs[0].W, 30+2*5+2*2)
	boxNear(t, "button height", cs[0].H, 40+2*3+2*2)
	boxNear(t, "child x", c.X-cs[0].X, 5+2)
	boxNear(t, "child y", c.Y-cs[0].Y, 3+2)
}

func TestButtonKidsCSSHeightWins(t *testing.T) {
	cs, _ := buttonLayout(t, `<body style="margin:0"><button style="padding:0;border:0;height:60pt">`+
		`<div style="height:20pt;width:30pt">x</div></button></body>`)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	boxNear(t, "button height", cs[0].H, 60)
	boxNear(t, "button width", cs[0].W, 30)
}

func TestButtonKidsNowrapBandStaysInline(t *testing.T) {
	cs, _ := buttonLayout(t, `<body style="margin:0"><div style="white-space:nowrap;overflow-x:auto">`+
		`<button style="padding:0;border:0;margin:0"><div style="height:40pt;width:50pt">a</div></button>`+
		`<button style="padding:0;border:0;margin:0"><div style="height:40pt;width:50pt">b</div></button>`+
		`<button style="padding:0;border:0;margin:0"><div style="height:40pt;width:50pt">c</div></button>`+
		`</div></body>`)
	if len(cs) != 3 {
		t.Fatalf("Controls = %d, want 3", len(cs))
	}
	for i, c := range cs {
		boxNear(t, "width", c.W, 50)
		boxNear(t, "height", c.H, 40)
		if i > 0 {
			boxNear(t, "same row", c.Y, cs[0].Y)
			if c.X < cs[i-1].X+50-0.01 {
				t.Errorf("button %d x = %v, want >= %v (side by side)", i, c.X, cs[i-1].X+50)
			}
		}
	}
}

func TestButtonKidsInFlexItem(t *testing.T) {
	cs, g := buttonLayout(t, `<body style="margin:0"><div style="display:flex">`+
		`<button style="padding:5pt;border:0;margin:0"><div id="c" style="height:40pt;width:50pt">a</div></button></div></body>`)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	boxNear(t, "button width", cs[0].W, 60)
	boxNear(t, "button height", cs[0].H, 50)
	if _, ok := g["c"]; !ok {
		t.Error("child has no BoxGeometry in a flex item button")
	}
}

func TestButtonKidsCSSWidthSizesWholeBox(t *testing.T) {
	// A CSS width sizes the whole control box, as for other controls,
	// not just the content the children flow into.
	cs, g := buttonLayout(t, `<body style="margin:0">`+
		`<button style="padding:5pt;border:0;margin:0;width:80pt"><div id="c" style="height:40pt">a</div></button></body>`)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	boxNear(t, "button width", cs[0].W, 80)
	boxNear(t, "button height", cs[0].H, 50)
	c, ok := g["c"]
	if !ok {
		t.Fatalf("child has no BoxGeometry: %+v", g)
	}
	boxNear(t, "child width", c.Width, 70)
	boxNear(t, "child x", c.X-cs[0].X, 5)
}

func TestButtonTextOnlyStaysLabel(t *testing.T) {
	pages := run(t, `<body style="margin:0"><button>OK</button></body>`)
	cs := allControls(pages)
	if len(cs) != 1 || cs[0].Kind != "button" {
		t.Fatalf("Controls = %+v, want one button", cs)
	}
}

func TestButtonKidsInlineOnlyStaysLabel(t *testing.T) {
	cs, _ := buttonLayout(t, `<body style="margin:0"><button><span>OK</span></button></body>`)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	if cs[0].H > 40 {
		t.Errorf("label button height = %v, want one line", cs[0].H)
	}
}

func TestButtonKidsDisplayKinds(t *testing.T) {
	kids := []struct{ name, child string }{
		{"block", `<div id="c" style="display:block;height:40pt">x</div>`},
		{"flex", `<div id="c" style="display:flex;height:40pt">x</div>`},
		{"inline-flex", `<div id="c" style="display:inline-flex;height:40pt">x</div>`},
		{"grid", `<div id="c" style="display:grid;height:40pt">x</div>`},
		{"table", `<table id="c" style="height:40pt"><tr><td>x</td></tr></table>`},
	}
	for _, k := range kids {
		t.Run(k.name, func(t *testing.T) {
			cs, g := buttonLayout(t, `<body style="margin:0"><button style="padding:0;border:0;margin:0">`+
				k.child+`</button></body>`)
			if len(cs) != 1 || cs[0].Kind != "button" {
				t.Fatalf("Controls = %+v, want one button", cs)
			}
			bg, ok := g["c"]
			if !ok {
				t.Fatalf("child has no BoxGeometry: %+v", g)
			}
			if k.name == "table" {
				// <table style="height:..."> does not reach its specified height
				// even in normal flow (a known limitation of table layout, not
				// specific to button), so check that the button follows the
				// child's laid-out height instead of expecting 40pt.
				boxNear(t, "button height", cs[0].H, bg.Height)
				return
			}
			boxNear(t, "button height", cs[0].H, 40)
		})
	}
}

func TestButtonSVGOnlyStaysLabel(t *testing.T) {
	cs, _ := buttonLayout(t, `<body style="margin:0"><button>`+
		`<svg width="10" height="10"><rect width="10" height="10" fill="red"/></svg></button></body>`)
	if len(cs) != 1 || cs[0].Kind != "button" {
		t.Fatalf("Controls = %+v, want one button", cs)
	}
	if cs[0].H >= 40 {
		t.Errorf("svg-only button height = %v, want about one line (< 40)", cs[0].H)
	}
}

func TestButtonKidsAbsolute(t *testing.T) {
	cs, _ := buttonLayout(t, `<body style="margin:0"><button style="position:absolute;top:10pt;left:10pt;padding:0;border:0;margin:0">`+
		`<div style="height:40pt;width:50pt">x</div></button></body>`)
	if len(cs) != 1 || cs[0].Kind != "button" {
		t.Fatalf("Controls = %+v, want one button", cs)
	}
	boxNear(t, "button height", cs[0].H, 40)
	boxNear(t, "button width", cs[0].W, 50)
}

// Issue #825: a row flex button holding an icon (an svg or canvas)
// plus text lays the pair out side by side instead of stacking the
// icon above the label. Other block content keeps the #593 flow path.

// buttonPages lays out src with the fixed invoice fonts, like
// buttonLayout's control pass, so control sizes and drawn items share
// one set of metrics.
func buttonPages(t *testing.T, src string) []*Page {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	opt := Options{PageWidth: 595.28, PageHeight: 841.89, BaseDir: "../../testdata", Continuous: true}
	pages, err := Layout(doc, css.ComputeStyles(doc, doc.StylesheetText), invoiceFonts(t), opt)
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

// buttonIconItems returns the image items and the text items drawn
// on pages.
func buttonIconItems(pages []*Page) ([]ImageItem, []TextItem) {
	var imgs []ImageItem
	for _, p := range pages {
		for _, it := range p.Items {
			if im, ok := it.(ImageItem); ok {
				imgs = append(imgs, im)
			}
		}
	}
	return imgs, textItems(pages)
}

// iconTextRow checks that the single icon image and the text s sit on
// one row inside the button control: the icon is vertically centered
// in the button, the pair is horizontally centered (the shrink-to-fit
// button holds 8pt of padding on each side of the pair), the text
// baseline is on the icon's row, and the text follows the icon with
// the given gap.
func iconTextRow(t *testing.T, src, s string, gap float64) Control {
	t.Helper()
	pages := buttonPages(t, src)
	cs := allControls(pages)
	if len(cs) != 1 || cs[0].Kind != "button" {
		t.Fatalf("Controls = %+v, want one button", cs)
	}
	c := cs[0]
	imgs, texts := buttonIconItems(pages)
	if len(imgs) != 1 {
		t.Fatalf("image items = %d, want 1 (the icon)", len(imgs))
	}
	img := imgs[0]
	var tx *TextItem
	for i := range texts {
		if texts[i].Text == s {
			tx = &texts[i]
		}
	}
	if tx == nil {
		t.Fatalf("no text item %q; texts: %v", s, texts)
	}
	nearPt(t, "icon vertical center", img.Y+img.H/2, c.Y+c.H/2)
	nearPt(t, "pair left padding", img.X-c.X, 8)
	nearPt(t, "gap between icon and text", tx.X-(img.X+img.W), gap)
	if tx.Y < img.Y || tx.Y > img.Y+img.H+6 {
		t.Errorf("text baseline %v not on the icon row %v..%v (stacked?)", tx.Y, img.Y, img.Y+img.H)
	}
	return c
}

func TestButtonIconTextInlineFlexRow(t *testing.T) {
	c := iconTextRow(t, `<body style="margin:0"><button style="display:inline-flex;align-items:center;gap:8pt;padding:0;border:0;margin:0">`+
		`<svg style="display:block" width="16" height="16"><rect width="16" height="16" fill="red"/></svg><span>Run</span></button></body>`,
		"Run", 8)
	// One line high and exactly icon + gap + label + padding wide.
	plain := allControls(buttonPages(t, `<body style="margin:0"><button style="padding:0;border:0;margin:0"><span>Run</span></button></body>`))
	if len(plain) != 1 {
		t.Fatalf("Controls = %d, want 1", len(plain))
	}
	nearPt(t, "button height", c.H, plain[0].H)
	nearPt(t, "button width", c.W, plain[0].W+12+8)
}

func TestButtonIconTextBlockSVGNoFlexStacks(t *testing.T) {
	// A plain (non-flex) button stacks a block-level icon above its
	// label, as a browser does: the #593 flow path is kept.
	cs, g := buttonLayout(t, `<body style="margin:0"><button style="padding:0;border:0;margin:0">`+
		`<svg id="i" style="display:block" width="16" height="16"><rect width="16" height="16" fill="red"/></svg><span>Run</span></button></body>`)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	if _, ok := g["i"]; !ok {
		t.Fatalf("svg child has no BoxGeometry (not flowed): %+v", g)
	}
	// Icon 12pt + one text line (~20pt), stacked.
	if cs[0].H < 28 {
		t.Errorf("button height = %v, want the icon stacked above the label (>= 28)", cs[0].H)
	}
}

func TestButtonIconTextColumnFlexStacks(t *testing.T) {
	// A column flex button stacks its block icon and label too.
	cs, _ := buttonLayout(t, `<body style="margin:0"><button style="display:flex;flex-direction:column;padding:0;border:0;margin:0">`+
		`<svg style="display:block" width="16" height="16"><rect width="16" height="16" fill="red"/></svg><span>Run</span></button></body>`)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	if cs[0].H < 28 {
		t.Errorf("button height = %v, want the icon stacked above the label (>= 28)", cs[0].H)
	}
}

func TestButtonBlockSVGOnlyStillFlows(t *testing.T) {
	// An icon-only button with a block SVG keeps the flow path: its
	// size is the icon's own size (no label padding) and the icon
	// keeps its box geometry.
	cs, g := buttonLayout(t, `<body style="margin:0"><button style="padding:0;border:0;margin:0">`+
		`<svg id="i" style="display:block" width="20" height="20"><rect width="20" height="20" fill="red"/></svg></button></body>`)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	// The size is the one the flow path gives on main: the icon's
	// width, and a height slightly above the icon's own.
	boxNear(t, "button width", cs[0].W, 15)
	boxNear(t, "button height", cs[0].H, 17.53125)
	ig, ok := g["i"]
	if !ok {
		t.Fatalf("svg child has no BoxGeometry (not flowed): %+v", g)
	}
	boxNear(t, "icon height", ig.Height, 15)
}

func TestButtonIconTextPercentGapFallsBack(t *testing.T) {
	// A percentage column-gap on an auto-width button is not resolved
	// against the containing block: the default icon gap applies.
	iconTextRow(t, `<body style="margin:0"><div style="width:200pt"><button style="display:inline-flex;column-gap:10%;padding:0;border:0;margin:0">`+
		`<svg style="display:block" width="16" height="16"><rect width="16" height="16" fill="red"/></svg><span>Run</span></button></div></body>`,
		"Run", ctrlIconGap)
}

func TestButtonCanvasIconFallbackTextNotLabel(t *testing.T) {
	// A canvas icon pairs with the label beside it; the canvas
	// fallback text is part of the icon, not an extra label.
	pages := buttonPages(t, `<body style="margin:0"><button style="padding:0;border:0;margin:0">`+
		`<canvas width="16" height="16">Fallback</canvas><span>Run</span></button></body>`)
	_, texts := buttonIconItems(pages)
	for _, ti := range texts {
		if strings.Contains(ti.Text, "Fallback") {
			t.Errorf("canvas fallback text drawn as label: %v", texts)
		}
	}
	iconTextRow(t, `<body style="margin:0"><button style="padding:0;border:0;margin:0">`+
		`<canvas width="16" height="16">Fallback</canvas><span>Run</span></button></body>`,
		"Run", ctrlIconGap)
}

func TestButtonIconTextInlineSVG(t *testing.T) {
	// An inline (not block) SVG icon next to a label is drawn too: the
	// label path used to drop the icon whenever a label was present.
	iconTextRow(t, `<body style="margin:0"><button style="padding:0;border:0;margin:0">`+
		`<svg width="16" height="16"><rect width="16" height="16" fill="red"/></svg><span>Run</span></button></body>`,
		"Run", ctrlIconGap)
}

func TestButtonBlockIconAndDivStillFlow(t *testing.T) {
	// A block icon beside real block content is not an icon+label
	// pair: the button keeps the #593 flow path.
	cs, g := buttonLayout(t, `<body style="margin:0"><button style="display:inline-flex;padding:0;border:0;margin:0">`+
		`<svg style="display:block" width="16" height="16"><rect width="16" height="16" fill="red"/></svg>`+
		`<div id="c" style="height:30pt">x</div></button></body>`)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	if _, ok := g["c"]; !ok {
		t.Fatalf("div child has no BoxGeometry (not flowed): %+v", g)
	}
	if cs[0].H < 40 {
		t.Errorf("button height = %v, want icon + div stacked (>= 40)", cs[0].H)
	}
}

func TestButtonIconTextShrinksToFit(t *testing.T) {
	// An icon larger than a CSS-sized button is scaled down to fit
	// inside it, like the mask icon, instead of overflowing.
	pages := buttonPages(t, `<body style="margin:0"><button style="display:inline-flex;width:40pt;height:20pt;padding:0;border:0;margin:0">`+
		`<svg style="display:block" width="32" height="32"><rect width="32" height="32" fill="red"/></svg><span>Run</span></button></body>`)
	cs := allControls(pages)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	c := cs[0]
	imgs, _ := buttonIconItems(pages)
	if len(imgs) != 1 {
		t.Fatalf("image items = %d, want 1 (the icon)", len(imgs))
	}
	img := imgs[0]
	if img.Y < c.Y-0.01 || img.Y+img.H > c.Y+c.H+0.01 || img.X < c.X-0.01 || img.X+img.W > c.X+c.W+0.01 {
		t.Errorf("icon %v,%v %vx%v overflows button %v,%v %vx%v", img.X, img.Y, img.W, img.H, c.X, c.Y, c.W, c.H)
	}
}

func TestButtonColumnFlexInlineIconNotPaired(t *testing.T) {
	// A column flex button stacks its contents; the label path does
	// not pair its inline icon with the label (the icon is left out,
	// as before Issue #825).
	pages := buttonPages(t, `<body style="margin:0"><button style="display:flex;flex-direction:column;padding:0;border:0;margin:0">`+
		`<svg width="16" height="16"><rect width="16" height="16" fill="red"/></svg><span>Run</span></button></body>`)
	imgs, _ := buttonIconItems(pages)
	if len(imgs) != 0 {
		t.Errorf("image items = %d, want 0 (no side-by-side pair in a column flex button)", len(imgs))
	}
}

func TestButtonTwoBlockIconsStillFlow(t *testing.T) {
	// Two block-level icons are more than the icon+label pair: the
	// button keeps the #593 flow path and stacks them.
	cs, _ := buttonLayout(t, `<body style="margin:0"><button style="padding:0;border:0;margin:0">`+
		`<svg style="display:block" width="16" height="32"><rect width="16" height="32" fill="red"/></svg>`+
		`<svg style="display:block" width="16" height="32"><rect width="16" height="32" fill="blue"/></svg></button></body>`)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	// Each SVG is 32px = 24pt high; stacked they need at least 48pt.
	if cs[0].H < 47 {
		t.Errorf("two-icon button height = %v, want the icons stacked (>= 47)", cs[0].H)
	}
}

func TestButtonTwoPicturesMixedDisplayStillFlow(t *testing.T) {
	// A block icon plus an inline icon are two pictures: the button
	// flows, so both svgs get a box and neither is dropped.
	_, g := buttonLayout(t, `<body style="margin:0"><button style="display:inline-flex;padding:0;border:0;margin:0">`+
		`<svg id="i1" style="display:block" width="16" height="16"><rect width="16" height="16" fill="red"/></svg>`+
		`<svg id="i2" width="16" height="16"><rect width="16" height="16" fill="blue"/></svg>`+
		`<span>Run</span></button></body>`)
	for _, id := range []string{"i1", "i2"} {
		if _, ok := g[id]; !ok {
			t.Errorf("svg %s has no BoxGeometry (not flowed): %+v", id, g)
		}
	}
}

func TestButtonIconTextWideIconFitsButton(t *testing.T) {
	// A pair that does not fit and whose icon is wider than the padded
	// inside keeps the icon within the button.
	pages := buttonPages(t, `<body style="margin:0"><button style="display:inline-flex;width:40pt;height:20pt;padding:0;border:0;margin:0">`+
		`<svg style="display:block" width="50" height="13"><rect width="50" height="13" fill="red"/></svg><span>Run</span></button></body>`)
	cs := allControls(pages)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	c := cs[0]
	imgs, _ := buttonIconItems(pages)
	if len(imgs) != 1 {
		t.Fatalf("image items = %d, want 1 (the icon)", len(imgs))
	}
	img := imgs[0]
	if img.X < c.X-0.01 || img.X+img.W > c.X+c.W+0.01 || img.Y < c.Y-0.01 || img.Y+img.H > c.Y+c.H+0.01 {
		t.Errorf("icon %v,%v %vx%v overflows button %v,%v %vx%v", img.X, img.Y, img.W, img.H, c.X, c.Y, c.W, c.H)
	}
}

func TestButtonIconWhitespaceOnlyLabelCentersIcon(t *testing.T) {
	// A whitespace-only label counts as no label: the icon is centered.
	pages := buttonPages(t, `<body style="margin:0"><button style="width:80pt;padding:0;border:0;margin:0">`+
		`<svg width="16" height="16"><rect width="16" height="16" fill="red"/></svg>   </button></body>`)
	cs := allControls(pages)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	c := cs[0]
	imgs, _ := buttonIconItems(pages)
	if len(imgs) != 1 {
		t.Fatalf("image items = %d, want 1 (the icon)", len(imgs))
	}
	nearPt(t, "icon center x", imgs[0].X+imgs[0].W/2, c.X+c.W/2)
}

func TestButtonKidsMultipleLines(t *testing.T) {
	one, _ := buttonLayout(t, `<body style="margin:0"><button style="padding:0;border:0;margin:0">`+
		`<div>line</div></button></body>`)
	two, _ := buttonLayout(t, `<body style="margin:0"><button style="padding:0;border:0;margin:0">`+
		`<div>line</div><div>line</div></button></body>`)
	if len(one) != 1 || len(two) != 1 {
		t.Fatalf("Controls = %d, %d, want 1 each", len(one), len(two))
	}
	if two[0].H <= one[0].H+1 {
		t.Errorf("two-line button height = %v, want > one-line %v", two[0].H, one[0].H)
	}
}

// Issue #850: an icon-only row flex button whose single icon is a
// block-level svg used to take the #593 flow path, which puts the icon
// at the content box's top left instead of centering it as the
// button's align-items / justify-content ask. The label path centers
// an adopted icon, so the button must not flow.
func TestButtonIconOnlyBlockSVGInRowFlexCentered(t *testing.T) {
	for _, display := range []string{"inline-flex", "flex"} {
		pages := buttonPages(t, `<body style="margin:0"><button style="display:`+display+`;align-items:center;justify-content:center;width:40pt;height:28pt;padding:0;border:0;margin:0">`+
			`<svg style="display:block" width="16" height="16"><rect width="16" height="16" fill="red"/></svg></button></body>`)
		cs := allControls(pages)
		if len(cs) != 1 || cs[0].Kind != "button" {
			t.Fatalf("%s: Controls = %+v, want one button", display, cs)
		}
		c := cs[0]
		imgs, _ := buttonIconItems(pages)
		if len(imgs) != 1 {
			t.Fatalf("%s: image items = %d, want 1 (the icon)", display, len(imgs))
		}
		img := imgs[0]
		nearPt(t, display+" icon width", img.W, 12)
		nearPt(t, display+" icon height", img.H, 12)
		nearPt(t, display+" icon vertical center", img.Y+img.H/2, c.Y+c.H/2)
		nearPt(t, display+" icon horizontal center", img.X+img.W/2, c.X+c.W/2)
	}
}

func TestButtonBlockIconBesideInlineElementStillFlows(t *testing.T) {
	// A block icon beside other element content (here an inline-block
	// span) with no text is not an icon-only button: the button keeps
	// the #593 flow path so neither child is dropped (Issue #850).
	_, g := buttonLayout(t, `<body style="margin:0"><button style="display:inline-flex;padding:0;border:0;margin:0">`+
		`<svg id="i" style="display:block" width="16" height="16"><rect width="16" height="16" fill="red"/></svg>`+
		`<span id="s" style="display:inline-block;width:10pt;height:10pt;background:blue"></span></button></body>`)
	for _, id := range []string{"i", "s"} {
		if _, ok := g[id]; !ok {
			t.Errorf("child %s has no BoxGeometry (not flowed): %+v", id, g)
		}
	}
}

func TestButtonIconOnlyOversizedIconScalesToFit(t *testing.T) {
	// An icon larger than a CSS-sized icon-only button is scaled down
	// to fit inside it (a percent-sized icon resolves against the
	// containing block, so this also keeps width:100% icons inside),
	// like the icon+label pair and the mask icon (Issue #850).
	pages := buttonPages(t, `<body style="margin:0"><button style="display:inline-flex;align-items:center;justify-content:center;width:24pt;height:24pt;padding:0;border:0;margin:0">`+
		`<svg style="display:block" width="48" height="48"><rect width="48" height="48" fill="red"/></svg></button></body>`)
	cs := allControls(pages)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	c := cs[0]
	imgs, _ := buttonIconItems(pages)
	if len(imgs) != 1 {
		t.Fatalf("image items = %d, want 1 (the icon)", len(imgs))
	}
	img := imgs[0]
	if img.W > c.W+0.01 || img.H > c.H+0.01 {
		t.Errorf("icon %vx%v overflows button %vx%v", img.W, img.H, c.W, c.H)
	}
	// The 48px icon measures 36pt and the button is 24pt, so the icon
	// is scaled to exactly fill the button (not merely kept inside it).
	nearPt(t, "scaled icon width", img.W, 24)
	nearPt(t, "scaled icon height", img.H, 24)
	nearPt(t, "icon vertical center", img.Y+img.H/2, c.Y+c.H/2)
	nearPt(t, "icon horizontal center", img.X+img.W/2, c.X+c.W/2)
}

func TestButtonBlockIconWithFloatedSiblingStillFlows(t *testing.T) {
	// A floated sibling is content the flow path draws; the label path
	// would drop it, so the button keeps the flow path (Issue #850).
	src := `<body style="margin:0"><button style="display:inline-flex;padding:0;border:0;margin:0">` +
		`<svg id="i" style="display:block" width="16" height="16"><rect width="16" height="16" fill="red"/></svg>` +
		`<span id="s" style="float:right;width:8pt;height:8pt;background:blue"></span></button></body>`
	_, g := buttonLayout(t, src)
	for _, id := range []string{"i", "s"} {
		if _, ok := g[id]; !ok {
			t.Errorf("child %s has no BoxGeometry (not flowed): %+v", id, g)
		}
	}
	// The geometry pass alone does not prove the span is drawn inside
	// the button: a floated child of a label-path button is only placed
	// by the page's float context (at the page's right edge), while the
	// flow path also draws it inside the button, whose box here sits at
	// the origin and is far narrower than the page.
	found := false
	for _, f := range fills(buttonPages(t, src)) {
		if f.Fill != nil && f.Fill.B > 0.9 && f.Fill.R < 0.1 && f.Fill.G < 0.1 && f.X < 100 {
			found = true
		}
	}
	if !found {
		t.Errorf("floated span not drawn inside the button (label path taken?)")
	}
}

func TestButtonBlockIconTitleTextIsNotALabel(t *testing.T) {
	// The text inside the icon itself (an svg <title>) is not a label:
	// with a textless sibling element the button keeps the flow path
	// instead of dropping the sibling (Issue #850).
	_, g := buttonLayout(t, `<body style="margin:0"><button style="display:inline-flex;padding:0;border:0;margin:0">`+
		`<svg id="i" style="display:block" width="16" height="16"><title>Menu</title><rect width="16" height="16" fill="red"/></svg>`+
		`<span id="s" style="display:inline-block;width:10pt;height:10pt;background:blue"></span></button></body>`)
	for _, id := range []string{"i", "s"} {
		if _, ok := g[id]; !ok {
			t.Errorf("child %s has no BoxGeometry (not flowed): %+v", id, g)
		}
	}
}

func TestButtonBlockIconWithAbsoluteBadgeStillFlows(t *testing.T) {
	// An absolutely positioned badge is drawn by the flow path (the
	// page's absolute machinery places it); the label path drops it
	// entirely, so the button keeps the flow path (Issue #850).
	pages := buttonPages(t, `<body style="margin:0"><button style="display:inline-flex;padding:0;border:0;margin:0">`+
		`<svg style="display:block" width="16" height="16"><rect width="16" height="16" fill="red"/></svg>`+
		`<span style="position:absolute;top:0;right:0;background:blue">3</span></button></body>`)
	found := false
	for _, f := range fills(pages) {
		if f.Fill != nil && f.Fill.B > 0.9 && f.Fill.R < 0.1 && f.Fill.G < 0.1 {
			found = true
		}
	}
	if !found {
		t.Errorf("badge background not drawn (dropped by the label path?)")
	}
	_, texts := buttonIconItems(pages)
	seen := false
	for _, ti := range texts {
		if ti.Text == "3" {
			seen = true
		}
	}
	if !seen {
		t.Errorf("badge text not drawn: %v", texts)
	}
}
