package layout

import (
	"math"
	"testing"
)

// Issue #521: positioned form controls must register in Page.Controls
// at their positioned geometry, like in-flow ones.

func controlByKind(t *testing.T, pages []*Page, kind string) Control {
	t.Helper()
	for _, c := range allControls(pages) {
		if c.Kind == kind {
			return c
		}
	}
	t.Fatalf("no %q control in %+v", kind, allControls(pages))
	return Control{}
}

func TestAbsoluteControlsRegister(t *testing.T) {
	cases := []struct {
		name, src, kind string
	}{
		{"absolute submit", `<div style="position:relative"><input type="submit" value="Go" style="position:absolute;left:100px;top:50px;width:80px;height:30px"></div>`, "submit"},
		{"fixed submit", `<input type="submit" value="Go" style="position:fixed;left:100px;top:50px;width:80px;height:30px">`, "submit"},
		{"absolute text", `<div style="position:relative"><input type="text" style="position:absolute;left:100px;top:50px;width:80px;height:30px"></div>`, "text"},
		{"absolute checkbox", `<div style="position:relative"><input type="checkbox" style="position:absolute;left:100px;top:50px;width:80px;height:30px"></div>`, "checkbox"},
		{"absolute button", `<div style="position:relative"><button style="position:absolute;left:100px;top:50px;width:80px;height:30px">Go</button></div>`, "button"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pages := run(t, `<body style="margin:0">`+tc.src)
			cs := allControls(pages)
			if len(cs) != 1 {
				t.Fatalf("Controls = %d, want 1", len(cs))
			}
			c := cs[0]
			if c.Kind != tc.kind {
				t.Errorf("Kind = %q, want %q", c.Kind, tc.kind)
			}
			// 100px, 50px, 80px x 30px at 0.75 pt/px.
			if math.Abs(c.X-75) > 0.5 || math.Abs(c.Y-37.5) > 0.5 ||
				math.Abs(c.W-60) > 0.5 || math.Abs(c.H-22.5) > 0.5 {
				t.Errorf("control = (%g,%g,%g,%g), want about (75,37.5,60,22.5)", c.X, c.Y, c.W, c.H)
			}
		})
	}
}

func TestAbsoluteSubmitDrawsLabel(t *testing.T) {
	pages := run(t, `<body style="margin:0"><input type="submit" value="Go" style="position:absolute;left:20px;top:20px;width:80px;height:30px">`)
	found := false
	for _, ti := range textItems(pages) {
		if ti.Text == "Go" {
			found = true
		}
	}
	if !found {
		t.Errorf("no TextItem %q; items: %v", "Go", textItems(pages))
	}
	if len(allControls(pages)) != 1 {
		t.Errorf("Controls = %d, want 1", len(allControls(pages)))
	}
}

func TestStaticSubmitRegistersOnce(t *testing.T) {
	pages := run(t, `<input type="submit" value="Go">`)
	if n := len(allControls(pages)); n != 1 {
		t.Errorf("Controls = %d, want 1", n)
	}
}

func TestAbsoluteNonControlNoEntry(t *testing.T) {
	pages := run(t, `<div style="position:absolute;left:10px;top:10px;width:50px;height:20px;background:#ccc">x</div>`)
	if n := len(allControls(pages)); n != 0 {
		t.Errorf("Controls = %d, want 0", n)
	}
}

func TestAbsoluteGaugeControlsDrawAndRegister(t *testing.T) {
	for _, tc := range []struct{ name, src, kind string }{
		{"progress", `<progress value="0.5" style="position:absolute;left:100px;top:50px;width:80px;height:30px"></progress>`, "progress"},
		{"meter", `<meter value="0.5" style="position:absolute;left:100px;top:50px;width:80px;height:30px"></meter>`, "meter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pages := run(t, `<body style="margin:0">`+tc.src)
			cs := allControls(pages)
			if len(cs) != 1 || cs[0].Kind != tc.kind {
				t.Fatalf("Controls = %+v, want one %q", cs, tc.kind)
			}
			rects := 0
			for _, p := range pages {
				for _, it := range p.Items {
					if _, ok := it.(RectItem); ok {
						rects++
					}
				}
			}
			if rects == 0 {
				t.Errorf("no RectItem drawn for absolute %s (gauge invisible)", tc.kind)
			}
		})
	}
}

func TestAbsoluteControlBottomAnchor(t *testing.T) {
	// Containing block is the 200px-high relative parent; the
	// control's border box bottom must sit 10px above its bottom.
	pages := run(t, `<body style="margin:0"><div style="position:relative;width:200px;height:200px">`+
		`<input type="submit" value="Go" style="position:absolute;left:0;bottom:10px;width:80px;height:30px;padding:5px;border:2px solid #000">`+
		`</div>`)
	cs := allControls(pages)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	c := cs[0]
	// Parent is 200px = 150pt tall. Border box: height 30px content
	// + 2*5px padding + 2*2px border = 44px = 33pt; bottom edge at
	// 150pt - 10px(7.5pt) = 142.5pt, so Y = 142.5 - 33 = 109.5.
	if math.Abs(c.Y+c.H-142.5) > 0.6 {
		t.Errorf("control bottom = %g, want about 142.5 (Y=%g H=%g)", c.Y+c.H, c.Y, c.H)
	}
	if math.Abs(c.H-33) > 0.6 {
		t.Errorf("control H = %g, want about 33", c.H)
	}
}

func TestAbsoluteControlVerticalStretch(t *testing.T) {
	// top+bottom with auto height stretches between the insets
	// (heightOverride path).
	pages := run(t, `<body style="margin:0"><div style="position:relative;width:200px;height:200px">`+
		`<input type="submit" value="Go" style="position:absolute;left:0;top:20px;bottom:20px;width:80px">`+
		`</div>`)
	cs := allControls(pages)
	if len(cs) != 1 {
		t.Fatalf("Controls = %d, want 1", len(cs))
	}
	c := cs[0]
	// Stretched height: 200px - 20px - 20px = 160px = 120pt, top at 15pt.
	if math.Abs(c.Y-15) > 0.6 || math.Abs(c.H-120) > 0.6 {
		t.Errorf("control = (Y=%g,H=%g), want about (15,120)", c.Y, c.H)
	}
}

const hiddenLabelSpan = `<span style="position:absolute;width:1px;height:1px;overflow:hidden">〜サブセクションを切り替えます。とても長い隠しラベルのテキスト</span>`

// Issue #518: an absolute icon-only button keeps its intrinsic height
// and ignores the out-of-flow visually-hidden label for its width.
func TestAbsoluteIconOnlyButtonSize(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="position:relative"><button style="position:absolute;left:10px;top:10px;border:1px solid #888"><span style="display:inline-block;width:12px;height:12px"></span>`+hiddenLabelSpan+`</button></div>`)
	c := controlByKind(t, pages, "button")
	if c.H < 15 {
		t.Errorf("H = %g, want >= 15", c.H)
	}
	if c.W > 60 {
		t.Errorf("W = %g, want <= 60", c.W)
	}
}

func TestAbsoluteTextButtonSize(t *testing.T) {
	abs := controlByKind(t, run(t, `<body style="margin:0"><div style="position:relative"><button style="position:absolute;left:10px;top:10px">送信する</button></div>`), "button")
	flow := controlByKind(t, run(t, `<body style="margin:0"><button>送信する</button>`), "button")
	if math.Abs(abs.W-flow.W) > 0.5 || math.Abs(abs.H-flow.H) > 0.5 {
		t.Errorf("absolute = %gx%g, in-flow = %gx%g", abs.W, abs.H, flow.W, flow.H)
	}
}

func TestInFlowButtonIgnoresHiddenLabel(t *testing.T) {
	c := controlByKind(t, run(t, `<body style="margin:0"><button><span style="display:inline-block;width:12px;height:12px"></span>`+hiddenLabelSpan+`<span style="display:none">表示されないはずのとても長いテキスト</span></button>`), "button")
	if c.W > 60 {
		t.Errorf("W = %g, want <= 60", c.W)
	}
}
