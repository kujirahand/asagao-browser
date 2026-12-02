//go:build asagao_js

package scripting

import (
	"strings"

	"github.com/kujirahand/html2pdf-go/internal/dom"
)

// innerHTML support (Issue #92): the getter serializes an
// element's children following the HTML fragment serializing
// algorithm, and the setter parses the value as a fragment in
// the element's context and replaces its children, mirroring
// appendChild for side effects: inserted scripts run when the
// element is connected, and inserted <style> texts are
// registered as document sheets so the next layout applies
// them. Registered sheets are not withdrawn when the element's
// innerHTML is set again — the cascade keeps the later rules,
// which is a known simplification.

// voidElements never have children or an end tag in HTML.
var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true,
	"embed": true, "hr": true, "img": true, "input": true,
	"link": true, "meta": true, "param": true, "source": true,
	"track": true, "wbr": true,
}

// rawTextElements have their text children serialized without
// escaping, per the fragment serializing algorithm.
var rawTextElements = map[string]bool{
	"script": true, "style": true, "iframe": true, "xmp": true,
	"noembed": true, "noframes": true, "noscript": true,
	"plaintext": true,
}

var (
	attrEscaper = strings.NewReplacer(
		"&", "&amp;", "\"", "&quot;", "\u00a0", "&nbsp;")
	textEscaper = strings.NewReplacer(
		"&", "&amp;", "<", "&lt;", ">", "&gt;", "\u00a0", "&nbsp;")
)

// innerHTMLOf serializes n's children as HTML. Attribute order
// follows dom.Node's map, so it is not the source order (the
// same documented limit as the other attribute APIs).
func innerHTMLOf(n *dom.Node) string {
	var sb strings.Builder
	for _, c := range n.Children {
		serializeHTML(c, &sb)
	}
	return sb.String()
}

func serializeHTML(n *dom.Node, sb *strings.Builder) {
	if n.IsText() {
		sb.WriteString(textEscaper.Replace(n.Text))
		return
	}
	sb.WriteByte('<')
	sb.WriteString(n.Tag)
	for name, val := range n.Attr {
		sb.WriteByte(' ')
		sb.WriteString(name)
		sb.WriteString("=\"")
		sb.WriteString(attrEscaper.Replace(val))
		sb.WriteByte('"')
	}
	sb.WriteByte('>')
	if voidElements[n.Tag] {
		return
	}
	raw := rawTextElements[n.Tag]
	for _, c := range n.Children {
		if raw && c.IsText() {
			sb.WriteString(c.Text)
			continue
		}
		serializeHTML(c, sb)
	}
	sb.WriteString("</")
	sb.WriteString(n.Tag)
	sb.WriteByte('>')
}

// setInnerHTML replaces n's children with the nodes parsed from
// s as a fragment in n's context.
func setInnerHTML(b *docBinding, n *dom.Node, s string) {
	nodes, sheets, err := dom.ParseFragment(n.Tag, s)
	if err != nil {
		nodes, sheets = nil, nil
	}
	for _, c := range n.Children {
		c.Parent = nil
	}
	n.Children = nil
	for _, c := range nodes {
		c.Parent = n
		n.Children = append(n.Children, c)
	}
	if b.document != nil {
		for _, t := range sheets {
			b.document.Sheets = append(b.document.Sheets, dom.SheetRef{Text: t})
		}
	}
	if b.scriptHook != nil && connectedTo(n, b.root) {
		// Collect first, in document order: a running inline
		// script may mutate the subtree being inserted.
		var scripts []*dom.Node
		var walk func(x *dom.Node)
		walk = func(x *dom.Node) {
			if x.Tag == "script" {
				scripts = append(scripts, x)
			}
			for _, ch := range x.Children {
				walk(ch)
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
		for _, sc := range scripts {
			b.scriptHook(sc)
		}
	}
}
