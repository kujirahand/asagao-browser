package css

import (
	"math"
	"testing"
)

// cqResolve parses s and resolves it against vp with a 12pt font.
func cqResolve(t *testing.T, s string, vp Viewport) float64 {
	t.Helper()
	l, ok := ParseLength(s)
	if !ok {
		t.Fatalf("ParseLength(%q) failed", s)
	}
	return l.ResolveVP(vp, 12, RootFontSize, 0)
}

func cqNear(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestCqwResolvesAgainstContainerWidth(t *testing.T) {
	vp := Viewport{W: 600, H: 450, ContainerW: 200}
	if got := cqResolve(t, "10cqw", vp); !cqNear(got, 20) {
		t.Errorf("10cqw = %v, want 20", got)
	}
	// vw is unaffected by the container.
	if got := cqResolve(t, "10vw", vp); !cqNear(got, 60) {
		t.Errorf("10vw = %v, want 60", got)
	}
}

func TestCqUnitsFallBackToViewport(t *testing.T) {
	vp := Viewport{W: 600, H: 450}
	for _, c := range []struct{ cq, vp string }{
		{"10cqw", "10vw"}, {"10cqmin", "10vmin"}, {"10cqmax", "10vmax"},
	} {
		if got, want := cqResolve(t, c.cq, vp), cqResolve(t, c.vp, vp); !cqNear(got, want) {
			t.Errorf("%s = %v, want %s = %v", c.cq, got, c.vp, want)
		}
	}
	// cqh stays a viewport unit.
	withC := Viewport{W: 600, H: 450, ContainerW: 100}
	if got := cqResolve(t, "10cqh", withC); !cqNear(got, 45) {
		t.Errorf("10cqh = %v, want 45", got)
	}
}

func TestCqminCqmaxContainerizeWidthOnly(t *testing.T) {
	vp := Viewport{W: 600, H: 450, ContainerW: 200}
	if got := cqResolve(t, "10cqmin", vp); !cqNear(got, 20) { // min(200, 450)
		t.Errorf("10cqmin = %v, want 20", got)
	}
	if got := cqResolve(t, "10cqmax", vp); !cqNear(got, 45) { // max(200, 450)
		t.Errorf("10cqmax = %v, want 45", got)
	}
}

func TestCqwInCalcAndMathFunctions(t *testing.T) {
	vp := Viewport{W: 600, H: 450, ContainerW: 400}
	if got := cqResolve(t, "calc(100cqw - 64px)", vp); !cqNear(got, 400-48) {
		t.Errorf("calc(100cqw - 64px) = %v, want 352", got)
	}
	if got := cqResolve(t, "min(calc(100cqw - 64px), 71.25rem)", vp); !cqNear(got, 352) {
		t.Errorf("min(calc(100cqw - 64px), 71.25rem) = %v, want 352", got)
	}
	if got := cqResolve(t, "max(10cqw, 100pt)", vp); !cqNear(got, 100) {
		t.Errorf("max(10cqw, 100pt) = %v, want 100", got)
	}
	if got := cqResolve(t, "calc(10cqmin * 2)", vp); !cqNear(got, 80) {
		t.Errorf("calc(10cqmin * 2) = %v, want 80", got)
	}
	// Without a container the calc terms fall back to the viewport.
	if got := cqResolve(t, "calc(100cqw - 60pt)", Viewport{W: 600, H: 450}); !cqNear(got, 540) {
		t.Errorf("calc(100cqw - 60pt) without container = %v, want 540", got)
	}
}

func TestCqwDefinitelyNegative(t *testing.T) {
	l, ok := ParseLength("calc(-10cqw)")
	if !ok || !l.DefinitelyNegative() {
		t.Errorf("calc(-10cqw) should be definitely negative (ok=%v)", ok)
	}
	l, ok = ParseLength("calc(10cqw - 5px)")
	if !ok || l.DefinitelyNegative() {
		t.Errorf("calc(10cqw - 5px) should not be definitely negative (ok=%v)", ok)
	}
}

func TestParseContainerType(t *testing.T) {
	for _, c := range []struct {
		in   string
		want string
		ok   bool
	}{
		{"normal", "", true},
		{"inline-size", "inline-size", true},
		{"size", "size", true},
		{"Inline-Size", "inline-size", true},
		{"inline-size block-size", "inline-size", true},
		{"block-size", "", true},
		{"bogus", "", false},
		{"", "", false},
	} {
		got, ok := parseContainerType(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("parseContainerType(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestContainerTypeApply(t *testing.T) {
	for _, c := range []struct{ prop, val, want string }{
		{"container-type", "inline-size", "inline-size"},
		{"container-type", "size", "size"},
		{"container-type", "normal", ""},
		{"container", "sidebar / inline-size", "inline-size"},
		{"container", "inline-size", "inline-size"},
		{"container", "sidebar / size", "size"},
		{"container", "sidebar", ""},
	} {
		s := defaultStyle()
		s.apply(c.prop, c.val, 12)
		if s.ContainerType != c.want {
			t.Errorf("%s: %s -> ContainerType %q, want %q", c.prop, c.val, s.ContainerType, c.want)
		}
	}
	// An invalid value is ignored.
	s := defaultStyle()
	s.apply("container-type", "inline-size", 12)
	s.apply("container-type", "bogus", 12)
	if s.ContainerType != "inline-size" {
		t.Errorf("invalid container-type changed the value to %q", s.ContainerType)
	}
	// Not inherited.
	if inheritFrom(s).ContainerType != "" {
		t.Error("container-type must not be inherited")
	}
}

func TestContainerTypeSupportedChecks(t *testing.T) {
	for _, v := range []string{"normal", "inline-size", "size", "inline-size block-size"} {
		if !supported["container-type"](v) {
			t.Errorf("container-type: %s should be supported", v)
		}
	}
	if supported["container-type"]("bogus") {
		t.Error("container-type: bogus should not be supported")
	}
	if !supported["container"]("sidebar / inline-size") {
		t.Error("container: sidebar / inline-size should be supported")
	}
}

// An invalid container shorthand is dropped as a whole: it must not
// clear a container-type set by an earlier declaration, and lint must
// agree (review finding).
func TestInvalidContainerShorthandDoesNotClear(t *testing.T) {
	s := &Style{}
	s.apply("container-type", "inline-size", 12)
	s.apply("container", "sidebar / bogus", 12)
	if s.ContainerType != "inline-size" {
		t.Errorf("invalid container shorthand changed the value to %q", s.ContainerType)
	}
	if supported["container"]("sidebar / bogus") {
		t.Error("container: sidebar / bogus should not be supported")
	}
	if supported["container"]("a / b / inline-size") {
		t.Error("container with two slashes should not be supported")
	}
}

// A container that is 0 wide still counts as a container when the
// layouter marks it as set.
func TestCqwZeroWidthContainer(t *testing.T) {
	vp := Viewport{W: 600, H: 450, ContainerW: 0, ContainerWSet: true}
	l, _ := ParseLength("100cqw")
	if got := l.ResolveVP(vp, 12, 12, 0); got != 0 {
		t.Errorf("100cqw in a 0-wide container = %v, want 0", got)
	}
}
