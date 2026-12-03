package css

import "testing"

// Issue #194: vmin/vmax inside calc() used to be folded into vw or vh
// at parse time, from whatever viewport was globally current. The
// terms now stay symbolic and pick their dimension from the viewport
// supplied at resolution time.
func TestCalcVMinVMaxResolvePerViewport(t *testing.T) {
	l, ok := ParseLength("calc(10vmin + 10vmax)")
	if !ok {
		t.Fatal("parse failed")
	}
	if l.Calc == nil || l.Calc.VMin != 10 || l.Calc.VMax != 10 || l.Calc.Vw != 0 || l.Calc.Vh != 0 {
		t.Fatalf("terms = %+v, want VMin=10, VMax=10 only", l.Calc)
	}
	// 600x450: 10% of 450 + 10% of 600 = 45 + 60.
	if got := l.ResolveVP(Viewport{W: 600, H: 450}, 12, 12, 0); !near(got, 105) {
		t.Errorf("landscape resolve = %v, want 105", got)
	}
	// The same parsed length under a portrait viewport: 30 + 90.
	if got := l.ResolveVP(Viewport{W: 300, H: 900}, 12, 12, 0); !near(got, 120) {
		t.Errorf("portrait resolve = %v, want 120", got)
	}
	mn, ok := ParseLength("calc(100vmin - 10px)")
	if !ok {
		t.Fatal("parse failed")
	}
	if got := mn.ResolveVP(Viewport{W: 300, H: 900}, 12, 12, 0); !near(got, 292.5) {
		t.Errorf("100vmin portrait = %v, want 292.5", got)
	}
	if got := mn.ResolveVP(Viewport{W: 900, H: 300}, 12, 12, 0); !near(got, 292.5) {
		t.Errorf("100vmin landscape = %v, want 292.5", got)
	}
}

func TestViewportFromMediaFallback(t *testing.T) {
	vp := ViewportFromMedia(Media{Width: 0, Height: 500})
	if want := DefaultMedia().Width * 0.75; !near(vp.W, want) {
		t.Errorf("W = %v, want default %v", vp.W, want)
	}
	if !near(vp.H, 375) {
		t.Errorf("H = %v, want 375", vp.H)
	}
}
