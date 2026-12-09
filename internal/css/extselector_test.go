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
	for _, bad := range []string{"", "a >", "> a", "a::before", "a:unknown-state", "a[", "p:nth-child(foo)"} {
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
