package layout

import "testing"

// Issue #809: a position:relative inline or inline-block box is the
// containing block of its absolutely positioned descendants, not the
// nearest positioned block-level ancestor or the page.

const abs809 = `position:absolute;top:0;left:0;right:0;bottom:0;display:block`

func box809(t *testing.T, src string) map[string]BoxGeometry {
	t.Helper()
	return tableBoxes(t, `<body style="margin:0">`+src+`</body>`)
}

// smallBox asserts g is a text-sized box at (x, y), far from the
// page-sized box the bug produced (595 x 842pt).
func smallBox(t *testing.T, what string, g BoxGeometry, x, y float64) {
	t.Helper()
	posNear(t, what+" x", g.X, x)
	posNear(t, what+" y", g.Y, y)
	if g.Width <= 0 || g.Width > 200 || g.Height <= 0 || g.Height > 60 {
		t.Errorf("%s size = %.1f x %.1f, want a text-sized box", what, g.Width, g.Height)
	}
}

func TestInlineBlockRelativeIsContainingBlock(t *testing.T) {
	g := box809(t, `<div style="width:500px"><span id="p" style="position:relative;display:inline-block">PLAYER-TEXT`+
		`<a id="a" href="#" style="`+abs809+`">X</a></span></div>`)
	smallBox(t, "a", g["a"], 0, g["a"].Y)
	if p, ok := g["p"]; ok {
		posNear(t, "a.width vs p", g["a"].Width, p.Width)
		posNear(t, "a.height vs p", g["a"].Height, p.Height)
	}
}

func TestInlineRelativeIsContainingBlock(t *testing.T) {
	g := box809(t, `<div style="width:500px"><span id="p" style="position:relative">PLAYER-TEXT`+
		`<a id="a" href="#" style="`+abs809+`">X</a></span></div>`)
	smallBox(t, "a", g["a"], 0, g["a"].Y)
	if p, ok := g["p"]; ok {
		posNear(t, "a.width vs p", g["a"].Width, p.Width)
	}
}

// The Wikipedia media-player shape: an overlay link filling the player
// with a full-height block inside it.
func TestInlineBlockRelativeOverlayLink(t *testing.T) {
	g := box809(t, `<div style="width:500px"><span id="p" style="position:relative;display:inline-block">PLAYER-TEXT`+
		`<a id="a" href="#" style="`+abs809+`"><span id="s" style="display:block;height:100%">Y</span></a></span></div>`)
	a, s := g["a"], g["s"]
	smallBox(t, "a", a, 0, a.Y)
	if s.X < a.X-0.6 || s.Y < a.Y-0.6 || s.X+s.Width > a.X+a.Width+0.6 || s.Y+s.Height > a.Y+a.Height+0.6 {
		t.Errorf("inner span %+v escapes the link %+v", s, a)
	}
}

// A relative offset on the inline ancestor moves its absolute child too.
func TestInlineRelativeOffsetMovesAbsoluteChild(t *testing.T) {
	base := box809(t, `<div style="width:500px"><span style="position:relative">PLAYER-TEXT`+
		`<a id="a" href="#" style="`+abs809+`">X</a></span></div>`)["a"]
	g := box809(t, `<div style="width:500px"><span style="position:relative;left:20px;top:10px">PLAYER-TEXT`+
		`<a id="a" href="#" style="`+abs809+`">X</a></span></div>`)["a"]
	posNear(t, "shifted a.x", g.X, base.X+15)
	posNear(t, "shifted a.y", g.Y, base.Y+7.5)
	posNear(t, "shifted a.width", g.Width, base.Width)
}

// A static inline in between does not become the containing block.
func TestStaticInlineBetweenKeepsRelativeAncestor(t *testing.T) {
	g := box809(t, `<div style="width:500px"><span style="position:relative">PLAYER-TEXT`+
		`<span>mid<a id="a" href="#" style="`+abs809+`">X</a></span></span></div>`)
	smallBox(t, "a", g["a"], 0, g["a"].Y)
}

// An inline relative box without in-flow content collapses to a point.
func TestEmptyInlineRelativeCollapsesContainingBlock(t *testing.T) {
	g := box809(t, `<div style="width:500px"><span style="position:relative">`+
		`<a id="a" href="#" style="`+abs809+`">X</a></span></div>`)
	if a := g["a"]; a.Width > 1 {
		t.Errorf("a.width = %.1f, want ~0 (empty containing block)", a.Width)
	}
}

// Control: a relative block ancestor keeps working as before.
func TestRelativeBlockAncestorStillContainingBlock(t *testing.T) {
	g := box809(t, `<div id="p" style="position:relative;width:200px;height:50px">T`+
		`<a id="a" href="#" style="`+abs809+`">X</a></div>`)
	a := g["a"]
	posNear(t, "a.x", a.X, 0)
	posNear(t, "a.y", a.Y, 0)
	posNear(t, "a.width", a.Width, 150)
	posNear(t, "a.height", a.Height, 37.5)
}

// An out-of-flow box nested inside an atomic inline-block within the
// relative inline must not stretch the union: only in-flow fragments
// of the relative box count towards its size.
func TestInlineCBUnionIgnoresNestedAbsolute(t *testing.T) {
	g := box809(t, `<div style="width:500px"><span id="p" style="position:relative">AB`+
		`<span style="display:inline-block"><span style="display:block;width:40px;height:20px">C</span>`+
		`<span style="position:absolute;left:0;top:0;width:300px;height:200px">Z</span></span>`+
		`<a id="a" href="#" style="`+abs809+`">X</a></span></div>`)
	a := g["a"]
	if a.Width > 120 || a.Height > 60 {
		t.Errorf("a = %.1f x %.1f, want the in-flow union only (nested absolute must not stretch it)", a.Width, a.Height)
	}
}
