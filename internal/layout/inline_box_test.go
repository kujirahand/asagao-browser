package layout

import "testing"

// An inline element's box is its content plus padding and border on every
// side (Issue #529). The plain span with the same text gives the glyph
// width and the font's content-area height to compare against.
func TestInlineBoxPaddingBorder(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><p style="margin:0">`+
		`<span id="plain">A</span> `+
		`<span id="s" style="padding:10px;border:5px solid #000">A</span></p></body>`)
	plain, ok := g["plain"]
	if !ok || plain.Width <= 0 || plain.Height <= 0 {
		t.Fatalf("plain span has no box: %+v", g)
	}
	s, ok := g["s"]
	if !ok {
		t.Fatalf("padded span has no box: %+v", g)
	}
	// 10px padding + 5px border = 11.25pt per side.
	extra := 2 * (10 + 5) * 0.75
	boxNear(t, "Width", s.Width, plain.Width+extra)
	boxNear(t, "Height", s.Height, plain.Height+extra)
	boxNear(t, "ClientWidth", s.ClientWidth, plain.Width)
	boxNear(t, "ClientHeight", s.ClientHeight, plain.Height)
}

// Padding alone widens and heightens the box.
func TestInlineBoxPaddingOnly(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><p style="margin:0">`+
		`<span id="plain">AB</span> `+
		`<span id="s" style="padding:4pt 6pt">AB</span></p></body>`)
	plain, s := g["plain"], g["s"]
	if s.Width == 0 {
		t.Fatalf("padded span has no box: %+v", g)
	}
	boxNear(t, "Width", s.Width, plain.Width+12)
	boxNear(t, "Height", s.Height, plain.Height+8)
}

// A span wrapped over several lines spans them all, and its padding only
// sticks out at its own first and last edges, not past the parent.
func TestInlineBoxWrapped(t *testing.T) {
	words := ""
	for i := 0; i < 30; i++ {
		words += "word "
	}
	g := tableBoxes(t, `<body style="margin:0"><div id="p" style="width:120pt;margin:0">`+
		`<span id="plain">word</span> <span id="s" style="padding:0 5pt">`+words+`</span></div></body>`)
	plain, s, p := g["plain"], g["s"], g["p"]
	if s.Height < 2*plain.Height {
		t.Errorf("wrapped span Height = %v, want at least 2 lines (%v each)", s.Height, plain.Height)
	}
	if s.X < p.X-0.01 {
		t.Errorf("wrapped span X = %v sticks out left of the parent at %v", s.X, p.X)
	}
	if s.X+s.Width > p.X+p.Width+5.01 {
		t.Errorf("wrapped span right edge %v is past the parent's %v by more than the right padding", s.X+s.Width, p.X+p.Width)
	}
}

// A nested inline element gets its own box, inside its parent's.
func TestInlineBoxNested(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><p style="margin:0">`+
		`<span id="o" style="padding:3pt">x<b id="i" style="padding:2pt">yz</b></span></p></body>`)
	o, i := g["o"], g["i"]
	if o.Width == 0 || i.Width == 0 {
		t.Fatalf("missing boxes: %+v", g)
	}
	if i.X < o.X || i.X+i.Width > o.X+o.Width+0.01 {
		t.Errorf("inner box %+v not inside outer %+v", i, o)
	}
}

// A block's box is unaffected by inline fragments of its children.
func TestInlineBoxKeepsBlockBox(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0"><div id="d" style="width:100pt;height:40pt;padding:0">`+
		`<span style="padding:20pt">x</span></div></body>`)
	boxNear(t, "div Width", g["d"].Width, 100)
	boxNear(t, "div Height", g["d"].Height, 40)
}

// Repro for the review concern that trial layout (scratch) desyncs the
// fragment state: padded spans inside a float, a table cell and a flex
// item are all measured through scratch passes before the real pass.
func TestInlineBoxAfterScratchMeasure(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<div style="float:left"><span id="fl" style="padding:0 10px;border:5px solid">A</span></div>`+
		`<table><tr><td><span id="tb" style="padding:0 10px;border:5px solid">A</span></td></tr></table>`+
		`<div style="display:flex"><div><span id="fx" style="padding:0 10px;border:5px solid">A</span></div></div>`+
		`</body>`)
	for _, id := range []string{"fl", "tb", "fx"} {
		b, ok := g[id]
		if !ok {
			t.Fatalf("%s: no box recorded", id)
		}
		// width = glyph + padding 20 + border 10; the glyph alone is ~10px.
		if b.Width < px(35) {
			t.Errorf("%s: width = %v px, want >= 35 (padding/border lost, likely to a scratch pass)", id, b.Width/0.75)
		}
	}
}

// Fragments are also recorded for ancestors of replaced content and
// form controls, and a relative inline box follows its shift. (The img
// needs a loadable src: the engine creates no cell at all for an image
// it cannot load. The relative comparison uses separate paragraphs
// because the engine does not reserve inline padding in the line, so
// a following sibling does not start where a reserving engine would
// put it.)
func TestInlineBoxReplacedAndRelative(t *testing.T) {
	g := tableBoxes(t, `<body style="margin:0">`+
		`<p><span id="wi" style="padding:0 10px"><img width="40" height="20" src="data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8DwHwAFAAH/q842iQAAAABJRU5ErkJggg=="></span></p>`+
		`<p><span id="wn" style="padding:0 10px"><input size="5"></span></p>`+
		`<p id="p1"><span id="rel" style="position:relative;left:10px;top:5px;padding:0 10px">A</span></p>`+
		`<p id="p2"><span id="plain" style="padding:0 10px">A</span></p>`+
		`</body>`)
	if b := g["wi"]; b.Width < px(40+20)-1 {
		t.Errorf("span>img width = %v px, want about %v", b.Width/0.75, 60)
	}
	if b := g["wn"]; b.Width <= px(20) {
		t.Errorf("span>input width = %v px, want over 20 (control plus padding)", b.Width/0.75)
	}
	rel, plain := g["rel"], g["plain"]
	boxNear(t, "relative dx", rel.X-plain.X, px(10))
	boxNear(t, "relative dy", (rel.Y-g["p1"].Y)-(plain.Y-g["p2"].Y), px(5))
}
