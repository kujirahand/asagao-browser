package css

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// BenchmarkComputeStylesOpts measures the cascade over a text-heavy
// document (3000 paragraphs, 200 author rules), the fixture used for the
// Issue #464 profiling.
func BenchmarkComputeStylesOpts(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("<html><head><style>")
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&sb, ".c%d { margin: 1px; padding: 2px } ", i)
	}
	sb.WriteString("</style></head><body>")
	for i := 0; i < 3000; i++ {
		fmt.Fprintf(&sb, "<p class=\"c%d\">Hello world, this is a paragraph of text.</p>", i%50)
	}
	sb.WriteString("</body></html>")
	src := sb.String()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		b.Fatal(err)
	}
	i, j := strings.Index(src, "<style>"), strings.Index(src, "</style>")
	sheets := SheetsOf([]string{src[i+7 : j]})
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		ComputeStylesOpts(doc, sheets, nil, ComputeOptions{Media: DefaultMedia()})
	}
}

// BenchmarkComputeStylesClosedDetailsWide measures the cascade over one
// closed <details> with 5000 children and its <summary> as the last child
// (Issue #198). Without the first-summary memoization, every child would
// rescan all its siblings to find that summary.
func BenchmarkComputeStylesClosedDetailsWide(b *testing.B) {
	node := func(tag string, children ...*dom.Node) *dom.Node {
		n := &dom.Node{Tag: tag}
		for _, c := range children {
			c.Parent = n
			n.Children = append(n.Children, c)
		}
		return n
	}
	text := func(s string) *dom.Node { return &dom.Node{Text: s} }
	kids := make([]*dom.Node, 0, 5001)
	for i := 0; i < 5000; i++ {
		kids = append(kids, node("p", text("content text")))
	}
	kids = append(kids, node("summary", text("Title")))
	body := node("body", node("details", kids...))
	node("html", body) // sets body.Parent
	doc := &dom.Document{Body: body}
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		ComputeStyles(doc, nil)
	}
}

// BenchmarkComputeStylesNestedDetails measures the cascade over a chain of
// 300 nested open <details> (Issue #198). The tree is built by hand because
// the HTML parser caps open-element depth at 512.
func BenchmarkComputeStylesNestedDetails(b *testing.B) {
	node := func(tag string, attr map[string]string, children ...*dom.Node) *dom.Node {
		n := &dom.Node{Tag: tag, Attr: attr}
		for _, c := range children {
			c.Parent = n
			n.Children = append(n.Children, c)
		}
		return n
	}
	text := func(s string) *dom.Node { return &dom.Node{Text: s} }
	var cur *dom.Node
	for i := 299; i >= 0; i-- {
		kids := []*dom.Node{
			node("summary", nil, text(fmt.Sprintf("Level %d", i))),
			node("p", nil, text("content text")),
		}
		if cur != nil {
			kids = append(kids, cur)
		}
		cur = node("details", map[string]string{"open": ""}, kids...)
	}
	body := node("body", nil, cur)
	node("html", nil, body) // sets body.Parent
	doc := &dom.Document{Body: body}
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		ComputeStyles(doc, nil)
	}
}
