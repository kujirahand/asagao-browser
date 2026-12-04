package layout

import "testing"

func gradientItems(pages []*Page) []GradientItem {
	var out []GradientItem
	for _, p := range pages {
		for _, it := range p.Items {
			if g, ok := it.(GradientItem); ok {
				out = append(out, g)
			}
		}
	}
	return out
}

// Issue #354: a gradient background on an inline element paints
// behind its text runs, the way a block's gradient paints its
// padding box. Wikipedia's main-page heading bands are exactly
// this: an inline span with a fading linear-gradient.
func TestInlineGradientBackground(t *testing.T) {
	pages := run(t, `<body><p><span style="background: linear-gradient(to right, rgb(210,231,255), rgba(210,231,255,0))">見出し</span></p></body>`)
	gs := gradientItems(pages)
	if len(gs) != 1 {
		t.Fatalf("gradient items = %d, want 1", len(gs))
	}
	g := gs[0]
	if !(g.W > 0) || !(g.H > 0) {
		t.Errorf("gradient box = %vx%v, want positive", g.W, g.H)
	}
	if len(g.Stops) != 2 {
		t.Fatalf("stops = %d, want 2", len(g.Stops))
	}
	if c := g.Stops[0].Color; c.R != 210.0/255 || c.B != 1 || c.A != 1 {
		t.Errorf("first stop = %+v, want rgb(210,231,255) opaque", c)
	}
	if c := g.Stops[1].Color; c.A != 0 {
		t.Errorf("last stop alpha = %v, want 0", c.A)
	}
	// The gradient's area is the run box itself.
	if g.GradX != g.X || g.GradW != g.W {
		t.Errorf("gradient area = %v/%v, want the run box %v/%v", g.GradX, g.GradW, g.X, g.W)
	}
}

// The Wikipedia cascade: a color shorthand first, then a gradient
// shorthand overriding it. The gradient wins and no color fill is
// painted for the run.
func TestInlineGradientShorthandOverride(t *testing.T) {
	pages := run(t, `<body><p><span style="background: rgb(224,239,255); background: linear-gradient(to right, rgb(210,231,255), rgba(210,231,255,0))">帯</span></p></body>`)
	if gs := gradientItems(pages); len(gs) != 1 {
		t.Fatalf("gradient items = %d, want 1", len(gs))
	}
	for _, p := range pages {
		for _, it := range p.Items {
			if r, ok := it.(RectItem); ok && r.Fill != nil {
				t.Errorf("unexpected color fill behind the gradient run: %+v", r)
			}
		}
	}
}

// An inner inline element with its own background color replaces
// the outer gradient for its own text only; the outer gradient
// still paints the runs around it.
func TestInlineGradientNestedColorWins(t *testing.T) {
	pages := run(t, `<body><p><span style="background: linear-gradient(to right, #f00, #00f)">aa <span style="background-color: #dddddd">bb</span> cc</span></p></body>`)
	if gs := gradientItems(pages); len(gs) == 0 {
		t.Error("outer gradient was not painted")
	}
	var fills int
	for _, p := range pages {
		for _, it := range p.Items {
			if r, ok := it.(RectItem); ok && r.Fill != nil && r.Fill.R == 0xdd/255.0 {
				fills++
			}
		}
	}
	if fills != 1 {
		t.Errorf("inner color fills = %d, want 1", fills)
	}
}

// A gradient and a color on the same inline element (color from a
// longhand after the shorthand) paint together: fill first, then
// the gradient over it, over the same run box.
func TestInlineGradientOverColor(t *testing.T) {
	pages := run(t, `<body><p><span style="background: linear-gradient(to right, rgba(255,0,0,0.5), rgba(255,0,0,0.5)); background-color: #00ff00">x</span></p></body>`)
	gs := gradientItems(pages)
	if len(gs) != 1 {
		t.Fatalf("gradient items = %d, want 1", len(gs))
	}
	var fill *RectItem
	for _, p := range pages {
		for _, it := range p.Items {
			if r, ok := it.(RectItem); ok && r.Fill != nil {
				rr := r
				fill = &rr
			}
		}
	}
	if fill == nil {
		t.Fatal("color fill under the gradient was not painted")
	}
	if fill.X != gs[0].X || fill.W != gs[0].W {
		t.Errorf("fill box %v/%v != gradient box %v/%v", fill.X, fill.W, gs[0].X, gs[0].W)
	}
}

// A ruby element's own gradient is adopted like any other inline
// background.
func TestInlineGradientOnRuby(t *testing.T) {
	pages := run(t, `<body><p><ruby style="background: linear-gradient(to right, #f00, #00f)">漢<rt>かん</rt></ruby></p></body>`)
	if gs := gradientItems(pages); len(gs) == 0 {
		t.Error("ruby gradient was not painted")
	}
}

// Two adjacent spans that share a class (and therefore the same
// gradient value) still paint one gradient per element: the
// gradient restarts at each element's own box.
func TestInlineGradientAdjacentSpans(t *testing.T) {
	pages := run(t, `<body><style>.g{background: linear-gradient(to right, #f00, #00f)}</style><p><span class="g">AAAA</span><span class="g">BBBB</span></p></body>`)
	gs := gradientItems(pages)
	if len(gs) != 2 {
		t.Fatalf("gradient items = %d, want 2 (one per span)", len(gs))
	}
	if gs[0].X == gs[1].X {
		t.Errorf("both gradients start at %v; the second span's gradient should restart at its own box", gs[0].X)
	}
}
