package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func modernStyle(t *testing.T, css, body, sel string) *Style {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	c := ComputeStyles(doc, []string{css})
	m, ok := CompileSelector(sel)
	if !ok {
		t.Fatalf("bad selector %q", sel)
	}
	var found *Style
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if found == nil && !n.IsText() && m.Matches(n) {
			found = c.Style(n)
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(doc.Body)
	if found == nil {
		t.Fatalf("no element matches %q", sel)
	}
	return found
}

func TestLogicalProperties(t *testing.T) {
	s := modernStyle(t, `#a{padding-inline:1px 2px;margin-block:3px;inset-inline-start:4px;border-block-end:5px solid red;inline-size:6px;max-inline-size:7px;flex-flow:column wrap;border-start-end-radius:8px}`,
		`<div id="a"></div>`, "#a")
	if s.Padding[Left].Value != 1 || s.Padding[Right].Value != 2 {
		t.Errorf("padding-inline = %v / %v", s.Padding[Left], s.Padding[Right])
	}
	if s.Margin[Top].Value != 3 || s.Margin[Bottom].Value != 3 {
		t.Errorf("margin-block = %v / %v", s.Margin[Top], s.Margin[Bottom])
	}
	if s.Inset[Left] == nil || s.Inset[Left].Value != 4 {
		t.Errorf("inset-inline-start = %v", s.Inset[Left])
	}
	if s.BorderWidth[Bottom].Value != 5 || s.BorderStyle[Bottom] != "solid" || s.BorderStyle[Top] != "none" {
		t.Errorf("border-block-end = %v %v", s.BorderWidth[Bottom], s.BorderStyle[Bottom])
	}
	if s.Width == nil || s.Width.Value != 6 || s.MaxWidth == nil || s.MaxWidth.Value != 7 {
		t.Errorf("inline-size / max-inline-size = %v / %v", s.Width, s.MaxWidth)
	}
	if s.FlexDirection != "column" || s.FlexWrap != "wrap" {
		t.Errorf("flex-flow = %s %s", s.FlexDirection, s.FlexWrap)
	}
}

func TestFlexFlowShorthandReset(t *testing.T) {
	tests := []struct {
		name, css, dir, wrap string
	}{
		{"omitted direction resets", `#a{flex-direction:column;flex-wrap:wrap} #a{flex-flow:wrap}`, "row", "wrap"},
		{"omitted wrap resets", `#a{flex-wrap:wrap} #a{flex-flow:column}`, "column", "nowrap"},
		{"both given", `#a{flex-flow:column wrap}`, "column", "wrap"},
		{"wrap only", `#a{flex-flow:wrap}`, "row", "wrap"},
		{"invalid ignored", `#a{flex-flow:bogus}`, "row", "nowrap"},
		{"invalid keeps earlier", `#a{flex-direction:column} #a{flex-flow:bogus}`, "column", "nowrap"},
		{"empty keeps earlier", `#a{flex-direction:column} #a{flex-flow:}`, "column", "nowrap"},
	}
	for _, tt := range tests {
		s := modernStyle(t, tt.css, `<div id="a"></div>`, "#a")
		if s.FlexDirection != tt.dir || s.FlexWrap != tt.wrap {
			t.Errorf("%s: %q -> %s %s, want %s %s", tt.name, tt.css, s.FlexDirection, s.FlexWrap, tt.dir, tt.wrap)
		}
	}
}

func TestVisibilityInheritsAndClipPath(t *testing.T) {
	s := modernStyle(t, `#p{visibility:hidden}#q{clip-path:inset(50%)}`, `<div id="p"><span id="c">x</span></div><div id="q"></div>`, "#c")
	if s.Visibility != "hidden" {
		t.Errorf("visibility not inherited: %q", s.Visibility)
	}
	q := modernStyle(t, `#q{clip-path:inset(50%)}`, `<div id="q"></div>`, "#q")
	if !q.EmptyClipPath {
		t.Error("clip-path: inset(50%) not recognized as empty")
	}
	for v, want := range map[string]bool{"inset(50%)": true, "inset(0 50%)": true, "inset(10%)": false, "rect(0 0 0 0)": true, "circle(0)": true, "circle(50%)": false, "none": false} {
		if got := isEmptyClipPath(v); got != want {
			t.Errorf("isEmptyClipPath(%q) = %v, want %v", v, got, want)
		}
	}
}

func TestNotStatePseudoMatches(t *testing.T) {
	s := modernStyle(t, `.vh:not(:focus):not(:active):not(:focus-within){clip-path:inset(50%)}`, `<span class="vh">x</span>`, ".vh")
	if !s.EmptyClipPath {
		t.Error(":not(:focus) rule did not apply")
	}
}

func TestMinMaxWidthBoxSizing(t *testing.T) {
	s := modernStyle(t, `#a{min-width:10px;max-width:20px;box-sizing:border-box}`, `<div id="a"></div>`, "#a")
	if s.MinWidth == nil || s.MinWidth.Value != 10 || s.MaxWidth == nil || s.MaxWidth.Value != 20 || !s.BorderBox {
		t.Errorf("min/max/box-sizing = %v %v %v", s.MinWidth, s.MaxWidth, s.BorderBox)
	}
}
