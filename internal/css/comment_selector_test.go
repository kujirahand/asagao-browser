package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func commentDoc(t *testing.T, body string) *dom.Document {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(`<html><body>` + body + `</body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func matchedIDs(t *testing.T, doc *dom.Document, sel string) string {
	t.Helper()
	m, ok := CompileSelector(sel)
	if !ok {
		t.Fatalf("%q rejected", sel)
	}
	var ids []string
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		if m.Matches(n) {
			ids = append(ids, n.Attr["id"])
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Body)
	return strings.Join(ids, ",")
}

func TestCommentsAreNotCountedAsSiblings(t *testing.T) {
	doc := commentDoc(t, `<div><!--$--><p id="a"></p><!--/$--><p id="b"></p><!--x--></div>`)
	for _, c := range [][2]string{
		{"p:first-child", "a"},
		{"p:nth-child(2)", "b"},
		{"p:last-child", "b"},
		{"p:nth-last-child(2)", "a"},
		{"p:nth-child(1 of p)", "a"},
		{"p + p", "b"},
		{"p ~ p", "b"},
		{"p:only-child", ""},
	} {
		if got := matchedIDs(t, doc, c[0]); got != c[1] {
			t.Errorf("%q matched %q, want %q", c[0], got, c[1])
		}
	}
}

func TestUniversalSelectorSkipsComments(t *testing.T) {
	doc := commentDoc(t, `<div id="d"><!--c--></div>`)
	m, ok := CompileSelector("*")
	if !ok {
		t.Fatal("rejected")
	}
	div := doc.Body.Children[0]
	if len(div.Children) != 1 || !div.Children[0].IsComment() {
		t.Fatalf("children = %+v", div.Children)
	}
	if m.Matches(div.Children[0]) {
		t.Error("* matched a comment node")
	}
	if !m.Matches(div) {
		t.Error("* did not match the div")
	}
}

func TestEmptyIgnoresComments(t *testing.T) {
	doc := commentDoc(t, `<div id="a"><!--c--></div><div id="b"><!--c-->x</div>`)
	if got := matchedIDs(t, doc, "div:empty"); got != "a" {
		t.Errorf(":empty matched %q, want a", got)
	}
}
