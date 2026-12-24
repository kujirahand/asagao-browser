//go:build asagao_js

package scripting

import (
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// innerHTML support (Issue #92): the getter serializes an
// element's children following the HTML fragment serializing
// algorithm, and the setter parses the value as a fragment in
// the element's context and replaces its children, mirroring
// appendChild for side effects: inserted scripts run when the
// element is connected, and inserted <style> texts are
// registered as document sheets so the next layout applies
// them — only for connected elements, since a detached subtree
// must not affect the document (a style registers when the
// subtree is inserted, through the appendChild path).
// Registered sheets are not withdrawn when the element's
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
// escaping, per the fragment serializing algorithm. noscript is
// not in the spec's list for a scripting-disabled document —
// this engine parses with scripting disabled, so noscript
// content is real elements whose text escapes like any other.
var rawTextElements = map[string]bool{
	"script": true, "style": true, "iframe": true, "xmp": true,
	"noembed": true, "noframes": true, "plaintext": true,
}

var (
	attrEscaper = strings.NewReplacer(
		"&", "&amp;", "\"", "&quot;", "\u00a0", "&nbsp;")
	textEscaper = strings.NewReplacer(
		"&", "&amp;", "<", "&lt;", ">", "&gt;", "\u00a0", "&nbsp;")
)

// innerHTMLOf serializes n's children as HTML. Attribute order
// follows dom.Node's map, so it is not the source order (the
// same documented limit as the other attribute APIs). When n is
// itself a raw text element, its text children are written raw,
// as the fragment serializing algorithm requires (Issue #421):
// serializeHTML's raw handling only covers an element serialized
// as a child of another.
func innerHTMLOf(n *dom.Node) string {
	var sb strings.Builder
	raw := rawTextElements[n.Tag]
	for _, c := range n.Children {
		if raw && c.IsText() {
			sb.WriteString(c.Text)
			continue
		}
		serializeHTML(c, &sb)
	}
	return sb.String()
}

func serializeHTML(n *dom.Node, sb *strings.Builder) {
	if n.Tag == commentTag {
		sb.WriteString("<!--")
		sb.WriteString(n.Text)
		sb.WriteString("-->")
		return
	}
	if n.IsText() {
		sb.WriteString(textEscaper.Replace(n.Text))
		return
	}
	sb.WriteByte('<')
	sb.WriteString(n.Tag)
	for _, e := range n.AttrEntries() {
		if e.Key == dom.CanvasBitmapAttr {
			continue
		}
		sb.WriteByte(' ')
		sb.WriteString(e.Name)
		sb.WriteString("=\"")
		sb.WriteString(attrEscaper.Replace(e.Value))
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
	setInnerHTMLIn(b, n, n.Tag, s)
}

// setInnerHTMLIn is setInnerHTML with an explicit parsing context tag,
// for a <template>'s contents fragment (parsed as in a template).
func setInnerHTMLIn(b *docBinding, n *dom.Node, ctx, s string) {
	nodes, sheets, err := dom.ParseFragment(ctx, s)
	if err != nil {
		nodes, sheets = nil, nil
	}
	b.migrateTemplates(nodes)
	b.replaceChildrenParsed(n, nodes, sheets)
}

// replaceChildrenParsed replaces n's children with nodes, already
// parsed (with their templates migrated), as the innerHTML setter
// does: one childList record, the sheets registered when n is
// connected to the main document, and connected scripts and links
// handed to their hooks. The HTML insertion methods' setHTML shares
// it (Issue #907).
func (b *docBinding) replaceChildrenParsed(n *dom.Node, nodes []*dom.Node, sheets []string) {
	defer b.syncChildList(n)
	oldChildren := append([]*dom.Node(nil), n.Children...)
	// Sequentially detach the old children, running the NodeIterator
	// pre-remove steps for each (Issue #860).
	b.preRemoveChildren(n)
	for _, c := range nodes {
		c.Parent = n
		n.Children = append(n.Children, c)
	}
	// The whole replacement is one childList record: the old
	// children removed, the parsed children added (Issue #391).
	b.childListMutating(n, append([]*dom.Node(nil), n.Children...), oldChildren, nil, nil)
	connectedMain := connectedTo(n, b.root)
	connectedAny := connectedMain || (b.frameConnected != nil && b.frameConnected(n))
	if b.document != nil && connectedMain {
		// Styles take effect only in a connected tree: a
		// detached element's <style> must not change the
		// document (it registers later, if the element is
		// inserted, through the appendChild path). Setting
		// innerHTML on a <style> element itself parses as
		// text, so register the element's new text directly.
		if n.Tag == "style" {
			sheets = append(sheets, textContent(n))
		}
		for _, t := range sheets {
			b.document.Sheets = append(b.document.Sheets, dom.SheetRef{Text: t})
		}
	}
	if (b.scriptHook != nil || b.linkHook != nil) && connectedAny {
		// Collect first, in document order: a running inline
		// script may mutate the subtree being inserted.
		var scripts, links []*dom.Node
		var walk func(x *dom.Node)
		walk = func(x *dom.Node) {
			if x.Tag == "script" {
				scripts = append(scripts, x)
			}
			if x.Tag == "link" {
				links = append(links, x)
			}
			for _, ch := range x.Children {
				walk(ch)
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
		if b.scriptHook != nil {
			for _, sc := range scripts {
				b.scriptHook(sc)
			}
		}
		if b.linkHook != nil {
			for _, l := range links {
				b.linkHook(l)
			}
		}
	}
}
