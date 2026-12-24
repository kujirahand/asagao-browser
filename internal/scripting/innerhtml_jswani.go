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
	nodes, sheets := parseLegacyFragment(ctx, s, nil, false)
	b.migrateTemplates(nodes)
	b.replaceChildrenParsed(n, nodes, sheets)
}

// setInnerHTMLResolved is setInnerHTMLIn for a value Trusted Types
// resolved (Issue #958): the fragment is sanitized with cfg when a
// policy's TrustedHTMLParserOptions carries one, and its scripts are
// marked already started unless the options' runScripts is true.
func setInnerHTMLResolved(b *docBinding, n *dom.Node, ctx, markup string, cfg *sanitizerConfig, run bool) {
	nodes, sheets := parseLegacyFragment(ctx, markup, cfg, !run)
	b.migrateTemplates(nodes)
	b.replaceChildrenParsed(n, nodes, sheets)
}

// parseLegacyFragment parses markup as a fragment in the context ctx
// for the legacy sinks (innerHTML, outerHTML) and returns the
// parentless nodes with the style texts to register. A non-nil cfg
// sanitizes them, and mark sets ScriptStarted on their scripts; both
// are only used when Trusted Types apply (Issue #958).
func parseLegacyFragment(ctx, markup string, cfg *sanitizerConfig, mark bool) ([]*dom.Node, []string) {
	nodes, sheets, err := dom.ParseFragment(ctx, markup)
	if err != nil {
		return nil, nil
	}
	if cfg != nil {
		nodes, sheets = sanitizeNodes(nodes, cfg)
	}
	if mark {
		markFragmentScriptsStarted(nodes)
	}
	return nodes, sheets
}

// sanitizeNodes sanitizes parsed fragment nodes with cfg through a
// temporary fragment holder and returns the nodes left, parentless,
// with the texts of the style elements left among them (Issue #958).
func sanitizeNodes(nodes []*dom.Node, cfg *sanitizerConfig) ([]*dom.Node, []string) {
	holder := &dom.Node{Tag: fragmentTag, Attr: map[string]string{}}
	for _, c := range nodes {
		c.Parent = holder
	}
	holder.Children = nodes
	sheets := cfg.sanitizeFragment(holder)
	out := holder.Children
	holder.Children = nil
	for _, c := range out {
		c.Parent = nil
	}
	return out, sheets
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
	// Scripts and links run in a connected shadow tree too (Issue
	// #958), while its styles stay out of the document's sheets.
	connectedAny := connectedMain || shadowConnectedTo(n, b.root) || (b.frameConnected != nil && b.frameConnected(n))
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

// runInsertedScripts hands the script elements in the trees rooted at
// nodes, in document order, to b.scriptHook when parent (where they
// were inserted) is connected (Issue #958). It serves the legacy sinks
// whose Trusted Types options resolved runScripts true; the hook skips
// scripts already started.
func (b *docBinding) runInsertedScripts(parent *dom.Node, nodes []*dom.Node) {
	if b.scriptHook == nil {
		return
	}
	if !connectedTo(parent, b.root) && !shadowConnectedTo(parent, b.root) && (b.frameConnected == nil || !b.frameConnected(parent)) {
		return
	}
	// Collect first: a running inline script may mutate the inserted
	// nodes.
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
	for _, c := range nodes {
		walk(c)
	}
	for _, sc := range scripts {
		b.scriptHook(sc)
	}
}
