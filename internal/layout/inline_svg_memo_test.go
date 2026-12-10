package layout

import (
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// TestInlineSVGSourceMemo: the serialization of an inline <svg> is built
// once per layouter and served from the memo afterwards. As in
// TestContentWidthsMemo, the DOM edit only makes the hit observable; real
// layouts never mutate the DOM while a layouter lives.
func TestInlineSVGSourceMemo(t *testing.T) {
	l, doc := memoLayouter(t, `<body><svg id="s" viewBox="0 0 10 10"><rect width="10" height="10"/></svg></body>`)
	var svg *dom.Node
	var find func(n *dom.Node)
	find = func(n *dom.Node) {
		if n.Attr["id"] == "s" {
			svg = n
		}
		for _, c := range n.Children {
			find(c)
		}
	}
	find(doc.Body)
	if svg == nil {
		t.Fatal("svg node not found")
	}
	first := l.inlineSVGSource(svg)
	if first == "" {
		t.Fatal("empty SVG source")
	}
	if len(l.svgMemo) != 1 {
		t.Fatalf("svgMemo has %d entries, want 1", len(l.svgMemo))
	}
	svg.Children[0].Attr["width"] = "99"
	if got := l.inlineSVGSource(svg); got != first {
		t.Fatal("repeat call was not served from the memo")
	}
}
