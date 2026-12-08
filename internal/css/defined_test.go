package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func TestDefinedPseudoClass(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<div><p>a</p><x-a>b</x-a><react-partial>c</react-partial></div>`))
	if err != nil {
		t.Fatal(err)
	}
	tags := func(sel string, defined func(string) bool) string {
		m, ok := CompileSelectorWithDefined(sel, defined)
		if !ok {
			t.Fatalf("%q rejected", sel)
		}
		var got []string
		var walk func(*dom.Node)
		walk = func(x *dom.Node) {
			if m.Matches(x) {
				got = append(got, x.Tag)
			}
			for _, c := range x.Children {
				walk(c)
			}
		}
		walk(doc.Body)
		return strings.Join(got, ",")
	}
	xa := func(name string) bool { return name == "x-a" }
	all := func(string) bool { return true }

	for _, tc := range []struct {
		name    string
		sel     string
		defined func(string) bool
		want    string
	}{
		{"plain element", "p:defined", nil, "p"},
		{"hyphen without checker", "x-a:defined", nil, ""},
		{"not defined without checker", ":not(:defined)", nil, "x-a,react-partial"},
		{"checker defines x-a", ":defined", xa, "body,div,p,x-a"},
		{"checker defines x-a, not", ":not(:defined)", xa, "react-partial"},
		{"all defined", ":not(:defined)", all, ""},
		{"react-partial undefined", "react-partial:not(:defined)", xa, "react-partial"},
		{"nested in :is", ":is(:defined)", xa, "body,div,p,x-a"},
		{"nested in :has", "div:has(> x-a:defined)", xa, "div"},
		{"nested in :has without checker", "div:has(> x-a:defined)", nil, ""},
		{"nth-of filter", "div > :nth-child(2 of :defined)", xa, "x-a"},
		{"descendant combinator", "div :defined", xa, "p,x-a"},
		{"sibling combinator", "p + :defined", xa, "x-a"},
	} {
		if got := tags(tc.sel, tc.defined); got != tc.want {
			t.Errorf("%s: %q = %q, want %q", tc.name, tc.sel, got, tc.want)
		}
	}

	m, ok := CompileSelector(":not(:defined)")
	if !ok || m == nil {
		t.Fatal("CompileSelector(\":not(:defined)\") rejected")
	}
}

// TestDefinedInCascade checks :defined inside a style sheet: a hyphenated
// element counts as defined only when the document records the name in
// DefinedCustomElements (what customElements.define() writes).
func TestDefinedInCascade(t *testing.T) {
	html := `<style>x-a { color: rgb(1, 1, 1); } x-a:defined { color: rgb(2, 2, 2); } x-a:not(:defined) { color: rgb(3, 3, 3); }</style><x-a>b</x-a>`
	find := func(doc *dom.Document) *dom.Node {
		var xa *dom.Node
		var walk func(*dom.Node)
		walk = func(x *dom.Node) {
			if x.Tag == "x-a" {
				xa = x
			}
			for _, c := range x.Children {
				walk(c)
			}
		}
		walk(doc.Body)
		return xa
	}
	doc, err := dom.Parse(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	if got := ComputeStyles(doc, doc.StylesheetText).Style(find(doc)).Color.R * 255; got != 3 {
		t.Errorf("undefined x-a color R = %v, want 3 (rgb(3, 3, 3))", got)
	}
	doc.DefinedCustomElements = map[string]bool{"x-a": true}
	if got := ComputeStyles(doc, doc.StylesheetText).Style(find(doc)).Color.R * 255; got != 2 {
		t.Errorf("defined x-a color R = %v, want 2 (rgb(2, 2, 2))", got)
	}
}
