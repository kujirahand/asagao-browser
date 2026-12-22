package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func TestCompileSelectorExtended(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<div id="r"><a href="x" data-k>1</a><p class="a b">2</p><dialog closedby="any"></dialog><i data-q='x"y'></i></div>`))
	if err != nil {
		t.Fatal(err)
	}
	count := func(sel string) int {
		m, ok := CompileSelector(sel)
		if !ok {
			t.Fatalf("%q rejected", sel)
		}
		n := 0
		var walk func(*dom.Node)
		walk = func(x *dom.Node) {
			if m.Matches(x) {
				n++
			}
			for _, c := range x.Children {
				walk(c)
			}
		}
		walk(doc.Body)
		return n
	}
	for sel, want := range map[string]int{
		"a[data-k]":              1,
		"dialog[closedby='any']": 1,
		"[href^=x]":              1,
		"[href$='x']":            1,
		"#r > a":                 1,
		"a + p":                  1,
		"a ~ dialog":             1,
		"div:first-child":        1,
		"#r > :first-child":      1,
		"#r > :last-child":       1,
		"p:not(.c)":              1,
		"p:not(.a)":              0,
		"a, p":                   2,
		"[class~=b]":             1,
		"[HREF=X i]":             1,
		`[data-q="x\"y"]`:        1,
		`i[data-q='x"y']`:        1,
	} {
		if got := count(sel); got != want {
			t.Errorf("%q: got %d, want %d", sel, got, want)
		}
	}
	// A known pseudo-element is a valid query selector that
	// matches nothing (DOM "match a selectors string"); an
	// unknown one (a::example) stays invalid.
	if got := count("a::before"); got != 0 {
		t.Errorf("\"a::before\": got %d, want 0", got)
	}
	for _, bad := range []string{"", "a >", "> a", "a::example", "a:unknown-state", "a[", "p:nth-child(foo)"} {
		if _, ok := CompileSelector(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestNotComplexSelectorArguments(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<div id="t1"><div class="root base"><i class="bar" id="b1"></i></div></div>` +
		`<div id="t2"><div class="base"></div><div class="root base"><i class="bar" id="b2"></i></div></div>` +
		`<div id="t3"><div class="a"><span class="b" id="b3"></span></div><span class="b" id="b4"></span></div>` +
		`<div id="t4"><p class="x" id="px"></p><p class="y" id="py"></p><p class="z" id="pz"></p></div>`))
	if err != nil {
		t.Fatal(err)
	}
	ids := func(sel string) string {
		m, ok := CompileSelector(sel)
		if !ok {
			t.Fatalf("%q rejected", sel)
		}
		var got []string
		var walk func(*dom.Node)
		walk = func(x *dom.Node) {
			if m.Matches(x) {
				got = append(got, x.Attr["id"])
			}
			for _, c := range x.Children {
				walk(c)
			}
		}
		walk(doc.Body)
		return strings.Join(got, ",")
	}
	for sel, want := range map[string]string{
		// Only the .root.base with no preceding .base sibling matches.
		"#t1 .root:not(.base + .base) .bar": "b1",
		"#t2 .root:not(.base + .base) .bar": "",
		// The subject itself matches the argument.
		"#t2 .root:not(.base + .root) .bar": "",
		"#t2 .root:not(.base ~ .root) .bar": "",
		// Descendant combinator inside :not().
		"#t3 span:not(.a .b)": "b4",
		// Comma lists mixing compound and complex arguments.
		"#t4 p:not(.x, .y + .z)": "py",
		"#t4 p:not(.x, .x + .y)": "pz",
	} {
		if got := ids(sel); got != want {
			t.Errorf("%q: got %q, want %q", sel, got, want)
		}
	}
	// Invalid arguments invalidate the whole selector (:not() is not forgiving).
	for _, bad := range []string{":not(.a +)", ":not(.a, > .b)", ":not(.a + .b::before)"} {
		if _, ok := CompileSelector(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestCompileSelectorRejectsDanglingQuotedEscape(t *testing.T) {
	for _, selector := range []string{`[data-value="unfinished\`, `[data-value='unfinished\`} {
		if _, ok := CompileSelector(selector); ok {
			t.Errorf("%q accepted", selector)
		}
	}
}
