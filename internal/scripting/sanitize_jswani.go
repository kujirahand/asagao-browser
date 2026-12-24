//go:build asagao_js

package scripting

import (
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Sanitizing (Issue #953, part 2): applying a sanitizerConfig to a
// parsed tree, for Document.parseHTML / parseHTMLUnsafe and the HTML
// insertion methods (setHTML, appendHTML, ... and their Unsafe
// variants).
//
// The spec sanitizes as the HTML parser builds the tree (the parser's
// sanitizer configuration): a node the configuration rejects is never
// inserted, and an element replaced with its children has them
// inserted in its place. asagao's parsers (dom.Parse and
// dom.ParseFragment over x/net/html) build the whole tree first, so the
// configuration is applied to the finished tree instead, with the same
// per-node decisions:
//
//   - a comment stays only when the configuration allows comments;
//   - a processing instruction stays only when its target is allowed;
//   - an element gets its sanitizer action: "Remove" drops it with its
//     children, "Replace with children" puts its (sanitized) children
//     in its place, and "Keep" keeps it with its disallowed attributes
//     removed and its children sanitized. With an elements allow-list
//     every element not on it is removed, custom elements and other
//     unknown names included;
//   - an attribute stays only when the allow / remove lists (global and
//     per-element) allow it, data-* follows dataAttributes, and with
//     javascriptURLs false a javascript: URL in a navigating URL
//     attribute (or a MathML href) and an SVG animation targeting href
//     are removed.
//
// The safe entry points run removeUnsafe on their copy of the
// configuration first (sanitizerConfigFromOptions), which is how the
// built-in safe baseline applies whatever the configuration allows.
//
// Tree construction itself (foster parenting, implied tbody and so on)
// is not affected by sanitizing in the spec either, so running it
// first gives the same structure. What the after-the-fact pass has to
// add is the parser's text merging: a character inserted next to a
// text node joins it, so the text around a removed node, or around and
// inside an unwrapped element, ends up as one text node (WPT
// sethtml-tree-construction.sub.dat: "a<table>b<tr><td>c</table>d"
// with table removed gives the single text "abd"). sanitizeList merges
// the text nodes its removals and unwrapping make adjacent.
//
// The pass runs on template elements before their content moves into
// the contents fragment (migrateTemplates), so it reaches the content
// through the children. A template's children are its contents, never
// its children in the DOM, so replacing a template with its children
// inserts nothing (WPT: "<template><b>Hello</b></template>" with
// replaceWithChildrenElements ["template"] gives an empty result).

// sanitizerAction is a sanitizer action of an element.
type sanitizerAction int

const (
	sanKeep sanitizerAction = iota
	sanRemove
	sanReplaceWithChildren
)

// elementAction is "get the sanitizer action for an element name".
func (c *sanitizerConfig) elementAction(n sanitizerName) sanitizerAction {
	if c.replaceWithChildrenElements.ok && containsName(c.replaceWithChildrenElements.v, n) {
		return sanReplaceWithChildren
	}
	if c.elements.ok {
		if indexElement(c.elements.v, n) < 0 {
			return sanRemove
		}
	} else if containsName(c.removeElements.v, n) {
		return sanRemove
	}
	return sanKeep
}

// allowsPI is "check if a sanitizer config allows processing
// instruction target".
func (c *sanitizerConfig) allowsPI(target string) bool {
	if c.processingInstructions.ok {
		return indexString(c.processingInstructions.v, target) >= 0
	}
	return indexString(c.removeProcessingInstructions.v, target) < 0
}

// sanitizerNavigatingURLAttributes is the built-in navigating URL
// attributes list: the HTML elements' navigating URL attributes and
// the SVG a element's href (in no namespace and in XLink).
var sanitizerNavigatingURLAttributes = []struct{ el, attr sanitizerName }{
	{sanitizerName{"a", nsXHTML}, sanitizerName{name: "href"}},
	{sanitizerName{"area", nsXHTML}, sanitizerName{name: "href"}},
	{sanitizerName{"form", nsXHTML}, sanitizerName{name: "action"}},
	{sanitizerName{"button", nsXHTML}, sanitizerName{name: "formaction"}},
	{sanitizerName{"input", nsXHTML}, sanitizerName{name: "formaction"}},
	{sanitizerName{"a", nsSVG}, sanitizerName{name: "href"}},
	{sanitizerName{"a", nsSVG}, sanitizerName{"href", nsXLink}},
}

// sanitizerAnimatingURLAttributes is the built-in animating URL
// attributes list.
var sanitizerAnimatingURLAttributes = []struct{ el, attr sanitizerName }{
	{sanitizerName{"animate", nsSVG}, sanitizerName{name: "attributeName"}},
	{sanitizerName{"animateTransform", nsSVG}, sanitizerName{name: "attributeName"}},
	{sanitizerName{"set", nsSVG}, sanitizerName{name: "attributeName"}},
}

func sanitizerPairListed(list []struct{ el, attr sanitizerName }, el, attr sanitizerName) bool {
	for _, p := range list {
		if p.el == el && p.attr == attr {
			return true
		}
	}
	return false
}

// containsJavascriptURL reports whether value parses as a URL whose
// scheme is javascript. Only the basic URL parser's scheme state
// matters here: leading and trailing C0 controls and spaces are
// stripped, ASCII tabs and newlines are removed anywhere, and the
// scheme is an ASCII alpha followed by alphanumerics, "+", "-" or "."
// up to a ":". Anything else has no scheme and, with no base URL,
// fails to parse.
func containsJavascriptURL(value string) bool {
	v := strings.TrimFunc(value, func(r rune) bool { return r <= 0x20 })
	v = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, v)
	i := strings.IndexByte(v, ':')
	if i <= 0 {
		return false
	}
	scheme := v[:i]
	for j := 0; j < len(scheme); j++ {
		ch := scheme[j]
		alpha := ('a' <= ch && ch <= 'z') || ('A' <= ch && ch <= 'Z')
		if j == 0 && !alpha {
			return false
		}
		if !alpha && !('0' <= ch && ch <= '9') && ch != '+' && ch != '-' && ch != '.' {
			return false
		}
	}
	return strings.EqualFold(scheme, "javascript")
}

// allowsAttribute is "check if a sanitizer config allows an
// attribute": attr with value on the element el, whose entry in the
// elements list (nil when there is none) is local.
func (c *sanitizerConfig) allowsAttribute(attr sanitizerName, value string, el sanitizerName, local *sanitizerElement) bool {
	if local != nil && local.removeAttributes.ok && containsName(local.removeAttributes.v, attr) {
		return false
	}
	if c.attributes.ok {
		if !containsName(c.attributes.v, attr) && !(local != nil && containsName(local.attributes.v, attr)) &&
			(!strings.HasPrefix(attr.name, "data-") || attr.ns != "" || !c.dataAttributes.v) {
			return false
		}
	} else {
		if local != nil && local.attributes.ok && !containsName(local.attributes.v, attr) {
			return false
		}
		if c.removeAttributes.ok && containsName(c.removeAttributes.v, attr) {
			return false
		}
	}
	if c.javascriptURLs.v {
		return true
	}
	if sanitizerPairListed(sanitizerNavigatingURLAttributes, el, attr) && containsJavascriptURL(value) {
		return false
	}
	if el.ns == nsMathML && attr.name == "href" && (attr.ns == "" || attr.ns == nsXLink) && containsJavascriptURL(value) {
		return false
	}
	if sanitizerPairListed(sanitizerAnimatingURLAttributes, el, attr) && (value == "href" || value == "xlink:href") {
		return false
	}
	return true
}

// sanitizeAttributes removes the attributes of the kept element n
// that the configuration does not allow, keeping the others in order.
func (c *sanitizerConfig) sanitizeAttributes(n *dom.Node) {
	el := sanitizerName{name: n.Tag, ns: n.NS}
	var local *sanitizerElement
	if c.elements.ok {
		if i := indexElement(c.elements.v, el); i >= 0 {
			local = &c.elements.v[i]
		}
	}
	for _, a := range n.AttrEntries() {
		if !c.allowsAttribute(sanitizerName{name: a.Local, ns: a.NS}, a.Value, el, local) {
			n.DeleteAttrEntry(a.Key)
		}
	}
}

// sanitizeList sanitizes the child list kids of parent (nil for a
// document's own children) and returns the new list, every node in it
// reparented to parent. Dropped nodes are detached.
func (c *sanitizerConfig) sanitizeList(kids []*dom.Node, parent *dom.Node) []*dom.Node {
	out := make([]*dom.Node, 0, len(kids))
	changed := false
	keep := func(k *dom.Node) {
		k.Parent = parent
		out = append(out, k)
	}
	drop := func(k *dom.Node) {
		k.Parent = nil
		changed = true
	}
	for _, k := range kids {
		switch {
		case k.Tag == commentTag:
			if c.comments.v {
				keep(k)
			} else {
				drop(k)
			}
		case k.Tag == piTag:
			if c.allowsPI(k.Attr["target"]) {
				keep(k)
			} else {
				drop(k)
			}
		case !isElementNode(k):
			// Text, the doctype and anything else that is not an
			// element, a comment or a processing instruction.
			keep(k)
		default:
			switch c.elementAction(sanitizerName{name: k.Tag, ns: k.NS}) {
			case sanRemove:
				drop(k)
			case sanReplaceWithChildren:
				drop(k)
				if isHTMLTemplate(k) {
					// Its children are its template contents (see
					// above), which do not take its place.
					continue
				}
				kept := c.sanitizeList(k.Children, parent)
				k.Children = nil
				out = append(out, kept...)
			default:
				c.sanitizeAttributes(k)
				k.Children = c.sanitizeList(k.Children, k)
				keep(k)
			}
		}
	}
	if changed {
		out = mergeAdjacentTexts(out)
	}
	return out
}

// mergeAdjacentTexts joins each run of adjacent text nodes in list
// into its first node, as the parser's character insertion would have.
func mergeAdjacentTexts(list []*dom.Node) []*dom.Node {
	out := list[:0]
	for _, k := range list {
		if n := len(out); n > 0 && k.IsText() && !k.CDATA && out[n-1].IsText() && !out[n-1].CDATA {
			out[n-1].Text += k.Text
			k.Parent = nil
			continue
		}
		out = append(out, k)
	}
	return out
}

// sanitizeFragment sanitizes the children of a parsed fragment holder
// and returns the texts of the style elements left in it, in tree
// order (template contents included, as dom.ParseFragment collects
// them), for the caller to register in place of the parser's list.
func (c *sanitizerConfig) sanitizeFragment(frag *dom.Node) []string {
	frag.Children = c.sanitizeList(frag.Children, frag)
	var sheets []string
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n.Tag == "style" {
			var sb strings.Builder
			for _, t := range n.Children {
				if t.IsText() {
					sb.WriteString(t.Text)
				}
			}
			sheets = append(sheets, sb.String())
		}
		for _, k := range n.Children {
			walk(k)
		}
	}
	walk(frag)
	return sheets
}

// sanitizeDocument sanitizes a document parsed by dom.Parse whose
// root element is root, and returns the new root: root itself, or the
// "#document" placeholder of a document left with no element when the
// html element is removed (WPT sanitizer-parseHTML.html, the "all"
// group). The document's own child list is sanitized too (comments
// before the html element), and ddoc.Body is repointed at the body
// that is left, or at a detached one as dom.Parse does for a document
// without one; document.body itself is looked up in the tree, so it is
// null then.
//
// dom.Parse keeps style elements out of the tree (their texts are only
// in ddoc.Sheets), so their sheets cannot follow the elements: they
// are all dropped when the configuration does not keep an HTML style
// element anywhere, and likewise the link sheets for link. A style
// kept by its own action but nested in a removed element keeps its
// sheet; this is a limitation of the extracted representation.
func (c *sanitizerConfig) sanitizeDocument(ddoc *dom.Document, root *dom.Node) *dom.Node {
	kids := ddoc.DocChildren
	if kids == nil {
		if ddoc.Doctype != nil {
			kids = append(kids, ddoc.Doctype)
		}
		kids = append(kids, root)
	}
	kids = c.sanitizeList(kids, nil)
	ddoc.DocChildren = kids
	newRoot := &dom.Node{Tag: "#document", Attr: map[string]string{}}
	for _, k := range kids {
		if isElementNode(k) {
			newRoot = k
			break
		}
	}
	if body := findBody(newRoot); body != nil {
		ddoc.Body = body
	} else {
		ddoc.Body = &dom.Node{Tag: "body", Attr: map[string]string{}, NS: nsXHTML}
	}
	keepStyle := c.elementAction(sanitizerName{"style", nsXHTML}) == sanKeep
	keepLink := c.elementAction(sanitizerName{"link", nsXHTML}) == sanKeep
	sheets := ddoc.Sheets[:0]
	for _, ref := range ddoc.Sheets {
		if (ref.Href == "" && keepStyle) || (ref.Href != "" && keepLink) {
			sheets = append(sheets, ref)
		}
	}
	ddoc.Sheets = sheets
	if !keepStyle {
		ddoc.StylesheetText = nil
	}
	return newRoot
}

// sanitizerConfigFromOptions is "get a sanitizer config from options"
// for options, the options dictionary (named dict in TypeError
// messages, which are prefixed with ctx) of a parse or insertion
// method. It returns nil when there is nothing to sanitize with: an
// unsafe method (safe false) given no sanitizer member. A safe method
// without one uses the "default" preset. The configuration is a fresh
// copy, set with permissive defaults for the unsafe methods, and the
// safe methods have the unsafe parts removed from it (removeUnsafe), so
// script-capable markup never survives them whatever the configuration
// allows. Neither the passed Sanitizer nor the built-in configuration
// changes (WPT sanitizer-base-immutable.html).
func (s *jswaniSession) sanitizerConfigFromOptions(options jswani.Value, safe bool, dict, ctx string) *sanitizerConfig {
	o := sanitizerReader{s: s, ctx: ctx}.dict(options, dict)
	spec := sanMember(o, "sanitizer")
	if sanAbsent(spec) {
		if !safe {
			return nil
		}
		spec = jswani.Undefined() // the "default" preset
	}
	c := s.sanitizerConfigFrom(spec, !safe, ctx)
	if safe {
		c.removeUnsafe()
	}
	return c
}

// isScriptContext reports whether target (an element, or a shadow
// root standing for its host) gives a script element as the fragment
// parsing context: the safe insertion methods then do nothing (parse
// HTML for insertion, step 1).
func isScriptContext(target *dom.Node) bool {
	ctx := target
	if ctx != nil && !isElementNode(ctx) {
		ctx = ctx.ShadowHost
	}
	return ctx != nil && isElementNode(ctx) && ctx.Tag == "script" &&
		(ctx.NS == nsXHTML || ctx.NS == nsSVG || ctx.NS == "")
}
