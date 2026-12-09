package css

import (
	"math"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func TestAspectRatioParse(t *testing.T) {
	cases := []struct {
		in        string
		wantRatio float64
		wantAuto  bool
	}{
		{"16/9", 16.0 / 9.0, false},
		{"16 / 9", 16.0 / 9.0, false},
		{"1.5", 1.5, false},
		{"auto", 0, true},
		{"auto 4/3", 4.0 / 3.0, true},
		{"auto 4 / 3", 4.0 / 3.0, true},
		{"4/3 auto", 4.0 / 3.0, true},
	}
	for _, c := range cases {
		s := defaultStyle()
		s.apply("aspect-ratio", c.in, 16)
		if math.Abs(s.AspectRatio-c.wantRatio) > 1e-9 || s.AspectRatioAuto != c.wantAuto {
			t.Errorf("aspect-ratio: %q -> (%v, %v), want (%v, %v)",
				c.in, s.AspectRatio, s.AspectRatioAuto, c.wantRatio, c.wantAuto)
		}
	}
}

func TestAspectRatioInvalidUntouched(t *testing.T) {
	for _, bad := range []string{"0/9", "16/0", "abc", "-2/1", "", "auto auto", "16//9"} {
		s := defaultStyle()
		s.apply("aspect-ratio", "16/9", 16)
		s.apply("aspect-ratio", bad, 16)
		if math.Abs(s.AspectRatio-16.0/9.0) > 1e-9 || s.AspectRatioAuto {
			t.Errorf("invalid aspect-ratio %q modified style to (%v, %v)", bad, s.AspectRatio, s.AspectRatioAuto)
		}
	}
}

func TestAspectRatioCascade(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<style>div{aspect-ratio:984/840}</style><div></div>`))
	if err != nil {
		t.Fatal(err)
	}
	divs := findAll(doc.Body, "div")
	if len(divs) != 1 {
		t.Fatalf("found %d div, want 1", len(divs))
	}
	st := ComputeStyles(doc, doc.StylesheetText).Style(divs[0])
	want := 984.0 / 840.0
	if math.Abs(st.AspectRatio-want) > 1e-9 || st.AspectRatioAuto {
		t.Errorf("AspectRatio = %v, AspectRatioAuto = %v, want (%v, false)", st.AspectRatio, st.AspectRatioAuto, want)
	}
}
