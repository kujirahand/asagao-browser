package layout

import (
	"math"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
)

// A background-position calc() with a percentage resolves the
// percentage against (area - tile), the same base as a plain
// percentage, not against the area alone.
func TestCalcBackgroundPositionPercentBase(t *testing.T) {
	l, ok := css.ParseLength("calc(100% - 10px)")
	if !ok {
		t.Fatal("calc(100% - 10px) did not parse")
	}
	if got := bgOffset(css.DefaultViewport(), l, 200, 50, 12, css.RootFontSize); math.Abs(got-142.5) > 0.01 {
		t.Errorf("bgOffset(calc(100%% - 10px), area=200, tile=50) = %v, want 142.5", got)
	}
	p, ok := css.ParseLength("50%")
	if !ok {
		t.Fatal("50% did not parse")
	}
	if got := bgOffset(css.DefaultViewport(), p, 200, 50, 12, css.RootFontSize); math.Abs(got-75) > 0.01 {
		t.Errorf("bgOffset(50%%, area=200, tile=50) = %v, want 75", got)
	}
}

func filledRects(p *Page) []RectItem {
	var rects []RectItem
	for _, it := range p.Items {
		if r, ok := it.(RectItem); ok && r.Fill != nil {
			rects = append(rects, r)
		}
	}
	return rects
}

func TestCalcMarginLeft(t *testing.T) {
	base := run(t, `<body style="margin:0"><div style="background:#eee">A</div></body>`)
	pages := run(t, `<body style="margin:0"><div style="margin-left:calc(10px + 20px);background:#eee">A</div></body>`)
	r0, r1 := filledRects(base[0]), filledRects(pages[0])
	if len(r0) != 1 || len(r1) != 1 {
		t.Fatalf("filled rects = %d, %d, want 1 each", len(r0), len(r1))
	}
	if d := r1[0].X - r0[0].X; math.Abs(d-22.5) > 0.01 {
		t.Errorf("box shifted by %v, want 22.5pt", d)
	}
}

func TestCalcWidthPercent(t *testing.T) {
	pages := run(t, `<body style="margin:0"><div style="width:200px"><div style="width:calc(50% - 10px);background:#eee">A</div></div></body>`)
	rects := filledRects(pages[0])
	if len(rects) != 1 {
		t.Fatalf("filled rects = %d, want 1", len(rects))
	}
	// 50% of 150pt minus 7.5pt.
	if want := 200*0.75*0.5 - 7.5; math.Abs(rects[0].W-want) > 0.01 {
		t.Errorf("width = %v, want %v", rects[0].W, want)
	}
}

// A plain block's height is not applied by this engine, so the height
// checks use a table cell, whose specified height is honored as a
// minimum: a calc() with a percentage stays as indefinite as a plain
// percentage, while a definite calc() resolves.
func TestCalcHeightPercentIsIndefinite(t *testing.T) {
	height := func(h string) float64 {
		hs := cellFills(t, `<table><tr><td style="`+h+`background-color:#000">A</td></tr></table>`)
		if len(hs) != 1 {
			t.Fatalf("fills = %d, want 1", len(hs))
		}
		return hs[0]
	}
	auto := height("")
	if got := height("height:50%;"); math.Abs(got-auto) > 0.01 {
		t.Errorf("height:50%% = %v, want auto height %v", got, auto)
	}
	if got := height("height:calc(50%);"); math.Abs(got-auto) > 0.01 {
		t.Errorf("height:calc(50%%) = %v, want auto height %v", got, auto)
	}
	if got := height("height:calc(20px + 20px);"); math.Abs(got-30) > 0.01 {
		t.Errorf("height:calc(20px + 20px) = %v, want 30", got)
	}
}
