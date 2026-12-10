package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #438: grid-auto-flow and the intrinsic width keywords.

func TestGridAutoFlowParse(t *testing.T) {
	cases := []struct{ in, want string }{
		{"column", "column"},
		{"row", "row"},
		{"dense", "row dense"},
		{"dense column", "column dense"},
		{"COLUMN Dense", "column dense"},
		{"row column", ""},
		{"column column", ""},
		{"sideways", ""},
	}
	for _, c := range cases {
		s := defaultStyle()
		s.apply("grid-auto-flow", c.in, 16)
		if s.GridAutoFlow != c.want {
			t.Errorf("grid-auto-flow: %q -> %q, want %q", c.in, s.GridAutoFlow, c.want)
		}
	}
	// An invalid value leaves the earlier one in place.
	s := defaultStyle()
	s.apply("grid-auto-flow", "column", 16)
	s.apply("grid-auto-flow", "bogus", 16)
	if s.GridAutoFlow != "column" {
		t.Errorf("after invalid value GridAutoFlow = %q, want column", s.GridAutoFlow)
	}
}

func TestWidthKeyword(t *testing.T) {
	for _, kw := range []string{"max-content", "min-content", "fit-content"} {
		s := defaultStyle()
		s.apply("width", "10px", 16)
		s.apply("width", kw, 16)
		if s.Width != nil || s.WidthKeyword != kw {
			t.Errorf("width: %s -> Width %v, WidthKeyword %q", kw, s.Width, s.WidthKeyword)
		}
	}
	s := defaultStyle()
	s.apply("width", "max-content", 16)
	s.apply("width", "10px", 16)
	if s.Width == nil || s.WidthKeyword != "" {
		t.Errorf("width: 10px after max-content -> Width %v, WidthKeyword %q", s.Width, s.WidthKeyword)
	}
	s = defaultStyle()
	s.apply("width", "max-content", 16)
	s.apply("width", "auto", 16)
	if s.Width != nil || s.WidthKeyword != "" {
		t.Errorf("width: auto after max-content -> Width %v, WidthKeyword %q", s.Width, s.WidthKeyword)
	}
}

func TestGridAutoFlowCascade(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<style>ul{display:grid;grid-auto-flow:column;width:max-content}</style><ul><li>a</li></ul>`))
	if err != nil {
		t.Fatal(err)
	}
	ul := findAll(doc.Body, "ul")
	if len(ul) != 1 {
		t.Fatalf("found %d ul, want 1", len(ul))
	}
	st := ComputeStyles(doc, doc.StylesheetText).Style(ul[0])
	if st.GridAutoFlow != "column" || st.WidthKeyword != "max-content" || st.Width != nil {
		t.Errorf("GridAutoFlow %q, WidthKeyword %q, Width %v", st.GridAutoFlow, st.WidthKeyword, st.Width)
	}
}
