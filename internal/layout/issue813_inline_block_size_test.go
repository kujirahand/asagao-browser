package layout

import "testing"

// Issue #813: an inline-block with an explicit width / height takes that
// size even when its content is only text. 232px x 32px = 174 x 24pt.

func box813(t *testing.T, src string) map[string]BoxGeometry {
	t.Helper()
	return tableBoxes(t, `<body style="margin:0">`+src+`</body>`)
}

func TestInlineBlockSpanExplicitSize(t *testing.T) {
	g := box813(t, `<div style="width:500px"><span id="b" style="display:inline-block;width:232px;height:32px;background:#def">A</span></div>`)["b"]
	posNear(t, "width", g.Width, 174)
	posNear(t, "height", g.Height, 24)
}

func TestInlineBlockDivExplicitSize(t *testing.T) {
	g := box813(t, `<div style="width:500px"><div id="b" style="display:inline-block;width:232px;height:32px;background:#fed">B</div></div>`)["b"]
	posNear(t, "width", g.Width, 174)
	posNear(t, "height", g.Height, 24)
}

// #809 interaction: a relative sized inline-block stays the containing
// block of its absolute child on the atomic path.
func TestInlineBlockSizedRelativeContainingBlock(t *testing.T) {
	g := box813(t, `<div style="width:500px"><span id="p" style="position:relative;display:inline-block;width:232px;height:32px">D`+
		`<a id="a" href="#" style="`+abs809+`">X</a></span></div>`)
	posNear(t, "p.width", g["p"].Width, 174)
	posNear(t, "p.height", g["p"].Height, 24)
	posNear(t, "a.x", g["a"].X, g["p"].X)
	posNear(t, "a.y", g["a"].Y, g["p"].Y)
	posNear(t, "a.width", g["a"].Width, g["p"].Width)
	posNear(t, "a.height", g["a"].Height, g["p"].Height)
}

func TestInlineBlockWidthOnly(t *testing.T) {
	sized := box813(t, `<div style="width:500px"><span id="b" style="display:inline-block;width:232px">A</span></div>`)["b"]
	plain := box813(t, `<div style="width:500px"><span id="b" style="display:inline-block">A</span></div>`)["b"]
	posNear(t, "width", sized.Width, 174)
	posNear(t, "height", sized.Height, plain.Height)
}

func TestInlineBlockHeightOnly(t *testing.T) {
	sized := box813(t, `<div style="width:500px"><span id="b" style="display:inline-block;height:32px">A</span></div>`)["b"]
	plain := box813(t, `<div style="width:500px"><span id="b" style="display:inline-block">A</span></div>`)["b"]
	posNear(t, "height", sized.Height, 24)
	posNear(t, "width", sized.Width, plain.Width)
}

// Control: no size means content size, well under the sized box.
func TestInlineBlockUnsizedStaysContentSized(t *testing.T) {
	g := box813(t, `<div style="width:500px"><span id="b" style="display:inline-block">A</span></div>`)["b"]
	if g.Width <= 0 || g.Width > 20 || g.Height <= 0 || g.Height > 24 {
		t.Errorf("unsized box = %.1f x %.1f, want content size", g.Width, g.Height)
	}
}

func TestInlineBlockPercentWidth(t *testing.T) {
	g := box813(t, `<div style="width:500px"><div id="b" style="display:inline-block;width:50%">A</div></div>`)["b"]
	posNear(t, "width", g.Width, 187.5)
}
