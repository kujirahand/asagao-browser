package dom

import (
	"slices"
	"strings"
)

// voidElements never have children or an end tag in HTML.
var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true,
	"embed": true, "hr": true, "img": true, "input": true,
	"link": true, "meta": true, "param": true, "source": true,
	"track": true, "wbr": true,
}

// rawTextElements have their text children serialized without escaping.
var rawTextElements = map[string]bool{
	"script": true, "style": true, "iframe": true, "xmp": true,
	"noembed": true, "noframes": true, "plaintext": true,
}

var (
	attrEscaper = strings.NewReplacer(
		"&", "&amp;", "\"", "&quot;", " ", "&nbsp;")
	textEscaper = strings.NewReplacer(
		"&", "&amp;", "<", "&lt;", ">", "&gt;", " ", "&nbsp;")
)

// RootOf returns the topmost ancestor of n (n itself when it has no parent).
// For a Document, RootOf(doc.Body) is the root element of the tree.
func RootOf(n *Node) *Node {
	for n != nil && n.Parent != nil {
		n = n.Parent
	}
	return n
}

// Serialize returns n and its descendants as an HTML string. Attributes are
// written in name order so the output is deterministic. Text and attribute
// values are escaped, void elements get no end tag, and the text of script
// and style elements is written as is.
func Serialize(n *Node) string {
	if n == nil {
		return ""
	}
	var sb strings.Builder
	serialize(n, &sb)
	return sb.String()
}

func serialize(n *Node, sb *strings.Builder) {
	if n.Tag == "#comment" {
		// Comment nodes (created via document.createComment in
		// the scripting layer) serialize as <!--data-->.
		sb.WriteString("<!--")
		sb.WriteString(n.Text)
		sb.WriteString("-->")
		return
	}
	if n.Tag == "#processing-instruction" {
		// Processing instructions (created via
		// document.createProcessingInstruction in the scripting
		// layer) serialize as <?target data?>.
		sb.WriteString("<?")
		sb.WriteString(n.Attr["target"])
		if n.Text != "" {
			sb.WriteByte(' ')
			sb.WriteString(n.Text)
		}
		sb.WriteString("?>")
		return
	}
	if n.IsText() {
		sb.WriteString(textEscaper.Replace(n.Text))
		return
	}
	sb.WriteByte('<')
	sb.WriteString(n.Tag)
	names := make([]string, 0, len(n.Attr))
	for name := range n.Attr {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if name == CanvasBitmapAttr {
			continue
		}
		sb.WriteByte(' ')
		sb.WriteString(name)
		sb.WriteString("=\"")
		sb.WriteString(attrEscaper.Replace(n.Attr[name]))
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
		serialize(c, sb)
	}
	sb.WriteString("</")
	sb.WriteString(n.Tag)
	sb.WriteByte('>')
}
