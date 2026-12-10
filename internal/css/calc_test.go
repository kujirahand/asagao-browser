package css

import (
	"math"
	"reflect"
	"testing"
)

func TestCalcResolve(t *testing.T) {
	const fs, root, base = 10.0, 12.0, 200.0
	tests := []struct {
		in   string
		want float64 // points
	}{
		{"calc(10px + 20px)", 22.5},
		{"calc(10px - 4px)", 4.5},
		{"calc(10px * 3)", 22.5},
		{"calc(3 * 10px)", 22.5},
		{"calc(30px / 2)", 11.25},
		{"calc(2 * (10px + 5px))", 22.5},
		{"calc((10px + 5px) * 2)", 22.5},
		{"calc(10px + calc(20px * 2))", 37.5},
		{"calc(calc(10px))", 7.5},
		{"CALC(10PX + 20PX)", 22.5},
		{"  calc( 10px+20px )  ", 22.5},
		{"calc(1in + 12pt)", 84},
		{"calc(25.4mm)", 72},
		{"calc(2.54cm)", 72},
		{"calc(50%)", 100},
		{"calc(100% - 10px)", 192.5},
		{"calc(50% - 10px)", 92.5},
		{"calc(50% + 1em + 1rem)", 100 + 10 + 12},
		{"calc(2em - 1rem)", 8},
		{"calc(-10px)", -7.5},
		{"calc(-(10px))", -7.5},
		{"calc(10px + -5px)", 3.75},
		{"calc(+10px)", 7.5},
		{"calc(10px - -5px)", 11.25},
		{"calc(100% / 4 + 2px)", 51.5},
	}
	for _, tt := range tests {
		l, ok := ParseLength(tt.in)
		if !ok {
			t.Errorf("ParseLength(%q) failed", tt.in)
			continue
		}
		if l.Unit != UnitCalc || l.Calc == nil {
			t.Errorf("ParseLength(%q) = %+v, want UnitCalc with terms", tt.in, l)
			continue
		}
		if got := l.Resolve(fs, root, base); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%q resolved to %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestCalcTerms(t *testing.T) {
	l, ok := ParseLength("calc(10px + 2em - 1rem + 25%)")
	if !ok || l.Calc == nil {
		t.Fatalf("parse failed: %+v %v", l, ok)
	}
	want := CalcTerms{Pt: 7.5, Em: 2, Rem: -1, Pct: 25, HasPct: true, HasLen: true}
	if !reflect.DeepEqual(*l.Calc, want) {
		t.Errorf("terms = %+v, want %+v", *l.Calc, want)
	}
}

func TestCalcPureNumber(t *testing.T) {
	tests := map[string]float64{
		"calc(1 + 2)":         3,
		"calc(2 * 3 - 1)":     5,
		"calc((1 + 1) / 4)":   0.5,
		"calc(1 - 1.5)":       -0.5,
		"calc(calc(2) * 0.5)": 1,
	}
	for in, want := range tests {
		l, ok := ParseLength(in)
		if !ok {
			t.Errorf("ParseLength(%q) failed", in)
			continue
		}
		if l.Unit != UnitNone || l.Calc != nil || math.Abs(l.Value-want) > 1e-9 {
			t.Errorf("ParseLength(%q) = %+v, want bare number %v", in, l, want)
		}
	}
}

func TestCalcInvalid(t *testing.T) {
	bad := []string{
		"calc()",
		"calc( )",
		"calc(10px * 10px)",
		"calc(10px / 10px)",
		"calc(10 / 10px)",
		"calc(10px / 0)",
		"calc(1 / 0)",
		"calc(10px + 5)",
		"calc(5 + 10px)",
		"calc(10px - 5)",
		"calc((10px + 5px)",
		"calc(10px + 5px))",
		"calc(10px + 5px) 3px",
		"calc(10px 5px)",
		"calc(10px +)",
		"calc(* 2)",
		"calc(10foo)",
		"calc(10px + )",
		"calc(abc)",
		"calc(10px",
		"calc(1e3px)",
	}
	for _, in := range bad {
		if l, ok := ParseLength(in); ok {
			t.Errorf("ParseLength(%q) = %+v, want failure", in, l)
		}
	}
}

func TestHasPercent(t *testing.T) {
	tests := map[string]bool{
		"10px":                false,
		"50%":                 true,
		"calc(10px + 20px)":   false,
		"calc(50% - 10px)":    true,
		"calc(50% - 50%)":     false, // the terms cancel out
		"calc(1em + 1rem)":    false,
		"calc(100% / 2)":      true,
		"calc(1 + 2)":         false,
		"calc(10px + 0 * 5%)": false,
	}
	for in, want := range tests {
		l, ok := ParseLength(in)
		if !ok {
			t.Errorf("ParseLength(%q) failed", in)
			continue
		}
		if got := l.HasPercent(); got != want {
			t.Errorf("HasPercent(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestCalcWithVar(t *testing.T) {
	doc, styles := compute(t, `<style>.c { width: calc(var(--thumb) / 2 + (100% - var(--thumb)) * var(--p)) }</style>`+
		`<div style="--thumb: 16px; --p: 0.5"><p class="c">x</p></div>`)
	s := styles.Style(find(doc.Body, "p"))
	if s.Width == nil || s.Width.Unit != UnitCalc || s.Width.Calc == nil {
		t.Fatalf("width = %+v, want a calc length", s.Width)
	}
	// 8px + (100% - 16px) * 0.5 = 0px + 50% in terms of px/%: 8px - 8px + 50%.
	want := CalcTerms{Pt: 0, Pct: 50}
	got := *s.Width.Calc
	if math.Abs(got.Pt-want.Pt) > 1e-9 || math.Abs(got.Pct-want.Pct) > 1e-9 || got.Em != 0 || got.Rem != 0 {
		t.Errorf("terms = %+v, want %+v", got, want)
	}
	if w := s.Width.Resolve(10, 12, 300); math.Abs(w-150) > 1e-9 {
		t.Errorf("resolved width = %v, want 150", w)
	}
}

func TestCalcHeightPercentPreserved(t *testing.T) {
	for _, v := range []string{"50%", "calc(50%)", "calc(100% - 10px)"} {
		doc, styles := compute(t, `<style>p { height: `+v+` }</style><p>x</p>`)
		s := styles.Style(find(doc.Body, "p"))
		if s.Height == nil || !s.Height.HasPercent() {
			t.Errorf("height: %s = %+v, want non-nil with HasPercent()", v, s.Height)
		}
	}
	doc, styles := compute(t, `<style>p { height: calc(10px + 2em) }</style><p>x</p>`)
	if s := styles.Style(find(doc.Body, "p")); s.Height == nil || s.Height.Unit != UnitCalc || s.Height.HasPercent() {
		t.Errorf("height with a percentage-free calc = %+v, want accepted without percent", s.Height)
	}
}

// A calc() whose terms are all non-positive is definitely negative and
// must be rejected by the same guards that reject a plain negative
// length (a calc Length's Value is zero, so a Value check alone would
// let it through). A calc() with mixed signs stays accepted.
func TestCalcNegativeGuards(t *testing.T) {
	doc, styles := compute(t, `<style>
		#neg { width: calc(-10px) }
		#mixed { width: calc(-10px + 20px) }
		#fs { font-size: calc(-2px) }
	</style><p id="neg">a</p><p id="mixed">b</p><p id="fs">c</p>`)
	byID := map[string]*Style{}
	for _, n := range findAll(doc.Body, "p") {
		byID[n.Attr["id"]] = styles.Style(n)
	}
	if s := byID["neg"]; s.Width != nil {
		t.Errorf("width: calc(-10px) accepted as %+v, want rejected", s.Width)
	}
	if s := byID["mixed"]; s.Width == nil {
		t.Errorf("width: calc(-10px + 20px) rejected, want accepted")
	} else if got := s.Width.Resolve(12, 12, 0); got != 7.5 {
		t.Errorf("width: calc(-10px + 20px) resolves to %v, want 7.5", got)
	}
	if s := byID["fs"]; s.FontSize.Value <= 0 {
		t.Errorf("font-size: calc(-2px) applied (font size %v), want the default kept", s.FontSize.Value)
	}
}

// Since Issue #353, calc() IS accepted in media features (without a
// percentage term); it is still rejected in HTML attributes.
func TestCalcNotInAttributes(t *testing.T) {
	for _, c := range []string{"min-width: calc(100px + 1px)", "max-width: calc(100px)", "width: calc(100px)"} {
		if parseMediaCond(c).bad {
			t.Errorf("calc() rejected in media feature %q", c)
		}
	}
	if !parseMediaCond("max-width: calc(100% - 10px)").bad {
		t.Errorf("calc() with a percentage accepted in a media feature")
	}
	doc, styles := compute(t, `<table width="calc(10px + 5px)"><tr><td>x</td></tr></table>`)
	if s := styles.Style(find(doc.Body, "table")); s.Width != nil {
		t.Errorf("width attribute accepted calc: %+v", s.Width)
	}
}

func TestCalcMathFunctions(t *testing.T) {
	vp := Viewport{W: 595.5, H: 700}
	const fs, root = 10.0, 12.0
	tests := []struct {
		in   string
		base float64
		want float64 // points
	}{
		{"calc(min(100px, 50%) - 10px)", 400, 90 * 0.75},
		{"calc(min(100cqw - 64px, 71.25rem) - 2px)", 0, 546},
		{"calc(max(1px, .0625rem) * 2)", 0, 1.5},
		{"calc(min(max(10px, 50px), 30px) + 5px)", 0, 35 * 0.75},
		{"calc(clamp(10px, 50%, 100px) + 5px)", 400, 105 * 0.75},
		{"calc(10px * min(2, 3))", 0, 20 * 0.75},
		{"calc(100px - min(30px, 50px))", 0, 70 * 0.75},
		{"calc(min(500px, 71.25rem))", 0, 500 * 0.75},
		{"calc(min(1px, 2px))", 0, 1 * 0.75},
	}
	for _, tt := range tests {
		l, ok := ParseLength(tt.in)
		if !ok {
			t.Errorf("ParseLength(%q) failed", tt.in)
			continue
		}
		if got := l.ResolveVP(vp, fs, root, tt.base); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%q = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestCalcMathFunctionsInvalid(t *testing.T) {
	for _, in := range []string{"calc(min(10px, red))", "calc(min(10px, 5))"} {
		if l, ok := ParseLength(in); ok {
			t.Errorf("ParseLength(%q) = %+v, want failure", in, l)
		}
	}
}

func TestCalcMathFunctionsPercentOnlyHasNoLen(t *testing.T) {
	for _, in := range []string{
		"calc(min(calc(10%), 20%))",
		"calc(min(max(10%, 20%), 30%))",
	} {
		l, ok := ParseLength(in)
		if !ok || l.Calc == nil {
			t.Fatalf("ParseLength(%q) failed: %+v %v", in, l, ok)
		}
		if l.Calc.HasLen || !l.Calc.HasPct {
			t.Errorf("%q HasLen=%v HasPct=%v, want false/true", in, l.Calc.HasLen, l.Calc.HasPct)
		}
	}
	l, _ := ParseLength("calc(min(calc(10%), 20%))")
	if got, want := l.ResolveVP(Viewport{W: 595.5, H: 700}, 10, 12, 400), 40.0; math.Abs(got-want) > 1e-9 {
		t.Errorf("resolved = %v, want %v", got, want)
	}
	l, ok := ParseLength("calc(min(10%, 20px))")
	if !ok || l.Calc == nil || !l.Calc.HasLen {
		t.Errorf("calc(min(10%%, 20px)) HasLen want true: %+v %v", l, ok)
	}
}

func TestCalcMathFunctionsFlags(t *testing.T) {
	neg := map[string]bool{
		"calc(min(-5px, 1px))":       true,
		"calc(min(5px, 1px) + 10px)": false,
	}
	for in, want := range neg {
		l, ok := ParseLength(in)
		if !ok {
			t.Fatalf("ParseLength(%q) failed", in)
		}
		if got := l.DefinitelyNegative(); got != want {
			t.Errorf("%q DefinitelyNegative = %v, want %v", in, got, want)
		}
	}
	l, ok := ParseLength("calc(min(50%, 10px) + 1px)")
	if !ok || !l.HasPercent() {
		t.Errorf("calc(min(50%%, 10px) + 1px): ok=%v HasPercent want true", ok)
	}
}

// TestChExResolution: ch and ex keep their own calc terms and resolve
// against the font metrics passed to ResolveFont; ResolveVP keeps the
// historical 0.5em approximation for both.
func TestChExResolution(t *testing.T) {
	vp := DefaultViewport()
	const fs = 40.0 // points; 0.5em = 20pt
	resolveFont := func(in string, chPt, exPt float64) float64 {
		l, ok := ParseLength(in)
		if !ok {
			t.Fatalf("ParseLength(%q) failed", in)
		}
		return l.ResolveFont(vp, fs, 16, 200, chPt, exPt)
	}
	resolveVP := func(in string) float64 {
		l, ok := ParseLength(in)
		if !ok {
			t.Fatalf("ParseLength(%q) failed", in)
		}
		return l.ResolveVP(vp, fs, 16, 200)
	}
	// wantVP is the ResolveVP result (0.5em approximation); it does not
	// depend on chPt/exPt, so rows that only vary those leave it 0 and
	// skip the check.
	tests := []struct {
		in         string
		chPt, exPt float64
		wantFont   float64
		wantVP     float64
	}{
		{"3ch", 30, 9, 90, 60},
		{"2ex", 30, 9, 18, 40},
		{"calc(10ch + 6px)", 30, 9, 304.5, 204.5},
		{"calc(2ex + 1px)", 30, 10, 20.75, 40.75},
		{"calc(10ch - 4ch)", 30, 9, 180, 120},
		{"calc(2 * 3ch)", 30, 9, 180, 120},
		{"calc(1em + 1ch)", 30, 9, 70, 60},
		{"min(10ch, 100px)", 30, 9, 75, 75},
		{"min(10ch, 100px)", 5, 9, 50, 0},
		{"max(2ex, 10px)", 30, 10, 20, 40},
	}
	for _, tt := range tests {
		if got := resolveFont(tt.in, tt.chPt, tt.exPt); math.Abs(got-tt.wantFont) > 1e-9 {
			t.Errorf("%q ResolveFont(chPt=%v, exPt=%v) = %v, want %v", tt.in, tt.chPt, tt.exPt, got, tt.wantFont)
		}
		if tt.wantVP != 0 {
			if got := resolveVP(tt.in); math.Abs(got-tt.wantVP) > 1e-9 {
				t.Errorf("%q ResolveVP = %v, want %v", tt.in, got, tt.wantVP)
			}
		}
	}
}

// TestHasCh: only lengths whose value can change with the font's '0'
// advance report true; a cancelled ch term (calc(1ch - 1ch)) resolves
// the same either way and reports false.
func TestHasCh(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"3ch", true},
		{"3ex", false},
		{"3em", false},
		{"10px", false},
		{"calc(1ch + 2px)", true},
		{"calc(1ch - 1ch)", false},
		{"calc(2ex + 1ch)", true},
		{"min(10ch, 100px)", true},
		{"min(10ex, 100px)", false},
		{"calc(min(5ch, 1em) + 2px)", true},
		{"calc(min(5ex, 1em) + 2px)", false},
		{"calc(0 * min(1ch, 10px))", false},
	}
	for _, tt := range tests {
		l, ok := ParseLength(tt.in)
		if !ok {
			t.Errorf("ParseLength(%q) failed", tt.in)
			continue
		}
		if got := l.HasCh(); got != tt.want {
			t.Errorf("%q HasCh = %v, want %v", tt.in, got, tt.want)
		}
	}
}
