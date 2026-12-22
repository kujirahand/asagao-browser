package css

import (
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func nodeByID(n *dom.Node, id string) *dom.Node {
	if n.Attr["id"] == id {
		return n
	}
	for _, c := range n.Children {
		if r := nodeByID(c, id); r != nil {
			return r
		}
	}
	return nil
}

// redIDs returns which of ids get a red background under the document
// src. The background is used because, unlike the text color, it is not
// inherited, so a child never picks up red from a matched ancestor.
func redIDs(t *testing.T, src string, ids ...string) map[string]bool {
	t.Helper()
	doc, styles := compute(t, src)
	red := mustColor(t, "#ff0000")
	out := map[string]bool{}
	for _, id := range ids {
		n := nodeByID(doc.Body, id)
		if n == nil {
			t.Fatalf("no element with id %q", id)
		}
		bg := styles.Style(n).BackgroundColor
		out[id] = bg != nil && *bg == red
	}
	return out
}

func wantRed(t *testing.T, got map[string]bool, red ...string) {
	t.Helper()
	want := map[string]bool{}
	for _, id := range red {
		want[id] = true
	}
	for id, g := range got {
		if g != want[id] {
			t.Errorf("%s red = %v, want %v", id, g, want[id])
		}
	}
}

func TestSheetAttributeSelectors(t *testing.T) {
	const body = `<p id="a" title="hello world" lang="en-US"></p>` +
		`<p id="b" title="Hello"></p>` +
		`<p id="c"></p>`
	cases := []struct {
		sel  string
		want []string
	}{
		{`p[title]`, []string{"a", "b"}},
		{`[title=Hello]`, []string{"b"}},
		{`[title="Hello"]`, []string{"b"}},
		{`[title='hello world']`, []string{"a"}},
		{`[title~=world]`, []string{"a"}},
		{`[lang|=en]`, []string{"a"}},
		{`[title^=hel]`, []string{"a"}},
		{`[title$=world]`, []string{"a"}},
		{`[title*=ell]`, []string{"a", "b"}},
		{`[title=hello i]`, []string{"b"}},
		{`[title="HELLO WORLD" i]`, []string{"a"}},
		{`[title=hello]`, nil},
	}
	for _, c := range cases {
		got := redIDs(t, `<style>`+c.sel+` { background-color: #ff0000 }</style>`+body, "a", "b", "c")
		t.Run(c.sel, func(t *testing.T) { wantRed(t, got, c.want...) })
	}
}

func TestSheetCombinators(t *testing.T) {
	const body = `<div id="d"><p id="p1"><span id="s1"></span></p><p id="p2"></p><h2 id="h"></h2><p id="p3"></p></div>`
	cases := []struct {
		sel  string
		want []string
	}{
		{`div > p`, []string{"p1", "p2", "p3"}},
		{`div > span`, nil},
		{`div span`, []string{"s1"}},
		{`p + p`, []string{"p2"}},
		{`h2 + p`, []string{"p3"}},
		{`p ~ p`, []string{"p2", "p3"}},
		{`h2 ~ p`, []string{"p3"}},
		{`p:first-child`, []string{"p1"}},
		{`p:last-child`, []string{"p3"}},
		{`span:only-child`, []string{"s1"}},
		{`p:not(#p2)`, []string{"p1", "p3"}},
	}
	for _, c := range cases {
		got := redIDs(t, `<style>`+c.sel+` { background-color: #ff0000 }</style>`+body, "p1", "p2", "p3", "s1", "h")
		t.Run(c.sel, func(t *testing.T) { wantRed(t, got, c.want...) })
	}
}

func TestSheetStructuralPseudoClasses(t *testing.T) {
	const body = `<section><p id="a"> </p><span id="b"></span><p id="c">C</p><p id="d"></p></section>`
	for _, tc := range []struct {
		selector string
		want     []string
	}{
		{"section > p:nth-child(2n + 1)", []string{"a", "c"}},
		{"p:nth-last-child(-n+2)", []string{"c", "d"}},
		{"p:nth-of-type(2), p:nth-last-of-type(1)", []string{"c", "d"}},
		{"p:first-of-type, span:only-of-type", []string{"a", "b"}},
		// p#a holds a whitespace-only text node, which counts
		// as content: only the truly childless p#d is :empty
		// (Selectors 4; the WPT selectors suite agrees).
		{"p:last-of-type:empty, p:first-of-type:empty", []string{"d"}},
	} {
		t.Run(tc.selector, func(t *testing.T) {
			// The later type selector has lower specificity.
			src := "<style>" + tc.selector + " { background-color: #ff0000 }" +
				"p, span { background-color: #0000ff }</style>" + body
			wantRed(t, redIDs(t, src, "a", "b", "c", "d"), tc.want...)
		})
	}
}

func TestSheetAttributeSpecificity(t *testing.T) {
	const body = `<input id="i" type="text">`
	// [type=text] beats the element selector, even when the element rule is later.
	wantRed(t, redIDs(t, `<style>[type=text] { background-color: #ff0000 } input { background-color: #0000ff }</style>`+body, "i"), "i")
	// ... and loses to an id selector.
	wantRed(t, redIDs(t, `<style>#i { background-color: #ff0000 } [type=text] { background-color: #0000ff }</style>`+body, "i"), "i")
	// On a tie the later rule wins.
	wantRed(t, redIDs(t, `<style>[type=text] { background-color: #0000ff } .x, [type=text] { background-color: #ff0000 }</style>`+`<input id="i" type="text">`, "i"), "i")
	// :not() counts as its argument, not as a pseudo-class plus its argument.
	wantRed(t, redIDs(t, `<style>input:not(#z) { background-color: #ff0000 } .q { background-color: #0000ff }</style><input id="i" class="q">`, "i"), "i")
}

func TestSheetUnmatchableSelectorKeepsList(t *testing.T) {
	const body = `<a id="a" class="x"></a><p id="p" class="x"></p>`
	for _, sel := range []string{
		`a:hover, .x`,
		`.x, a:hover`,
		`a::before, .x`,
		`a:nth-child(foo), .x`,
		`a:unknown-pseudo, .x`,
		`a:not(:hover), .x`,
		`[unclosed, .x`,
		`.x, [data-value="unfinished\`,
		`> .x, .x`,
		`, .x`,
	} {
		got := redIDs(t, `<style>`+sel+` { background-color: #ff0000 }</style>`+body, "a", "p")
		t.Run(sel, func(t *testing.T) { wantRed(t, got, "a", "p") })
	}
	// The unmatchable selector alone never matches.
	wantRed(t, redIDs(t, `<style>a:hover { background-color: #ff0000 }</style>`+body, "a", "p"))
}

func TestSheetRootStillMatches(t *testing.T) {
	doc, styles := compute(t, `<style>:root { color: #ff0000 }</style><p id="p">x</p>`)
	if got := styles.Style(nodeByID(doc.Body, "p")).Color; got != mustColor(t, "#ff0000") {
		t.Errorf("color = %v, want red inherited from :root", got)
	}
}

// KonaWiki3 drawer.css: class + descendant + attribute selector.
func TestSheetKonaWikiDrawerSelector(t *testing.T) {
	doc, styles := compute(t, `<style>.kona3-pagelist-tools input[type="text"] { flex: 1 1 12em; }</style>`+
		`<div class="kona3-pagelist-tools"><form><input id="in" type="text"><input id="cb" type="checkbox"></form></div>`+
		`<input id="out" type="text">`)
	in := styles.Style(nodeByID(doc.Body, "in"))
	if in.FlexGrow != 1 {
		t.Errorf("text input in tools: flex-grow = %v, want 1", in.FlexGrow)
	}
	for _, id := range []string{"cb", "out"} {
		if g := styles.Style(nodeByID(doc.Body, id)).FlexGrow; g != 0 {
			t.Errorf("%s: flex-grow = %v, want 0", id, g)
		}
	}
}
