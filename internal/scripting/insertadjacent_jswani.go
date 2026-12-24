//go:build asagao_js

package scripting

import (
	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// childIndex returns the index of c in parent.Children, or -1.
func childIndex(parent, c *dom.Node) int {
	for i, child := range parent.Children {
		if child == c {
			return i
		}
	}
	return -1
}

// insertAdjacentHTML implements Element.insertAdjacentHTML: it
// parses text as a fragment in the context the position implies
// (the parent element for beforebegin/afterend, the element itself
// otherwise) and splices the resulting nodes in. Style texts in the
// fragment register as document sheets when the insertion point is
// connected, like setInnerHTML. Scripts in the fragment never run:
// the fragment parser marks them already started, so b.scriptHook is
// not called and every parsed script gets ScriptStarted, which keeps
// it inert even when a detached container is inserted later (Issue
// #907).
// Position keywords are matched ASCII case-insensitively via
// asciiLower (createevent_jswani.go): strings.ToLower would also
// fold U+0130 (İ) to "i", wrongly accepting "beforebegİn"
// (Issue #907, WPT insert_adjacent_html).
func insertAdjacentHTML(vm *jswani.Runtime, b *docBinding, n *dom.Node, position, text string) {
	insertAdjacentHTMLWith(vm, b, n, position, text, nil, false)
}

// insertAdjacentHTMLWith is insertAdjacentHTML for a value Trusted
// Types resolved (Issue #958): a non-nil cfg (a policy's
// TrustedHTMLParserOptions configuration) sanitizes the parsed nodes,
// and run, set only when such options have runScripts true, leaves
// their scripts unmarked and hands them to b.scriptHook after the
// splice when the insertion point is connected.
func insertAdjacentHTMLWith(vm *jswani.Runtime, b *docBinding, n *dom.Node, position, text string, cfg *sanitizerConfig, run bool) {
	switch asciiLower(position) {
	case "beforebegin", "afterbegin", "beforeend", "afterend":
	default:
		panic(b.domExc("SyntaxError", "Failed to execute 'insertAdjacentHTML' on 'Element': The value provided ('"+position+"') is not one of 'beforeBegin', 'afterBegin', 'beforeEnd', or 'afterEnd'."))
	}
	var parent, context *dom.Node
	var index int
	switch asciiLower(position) {
	case "beforebegin":
		// No parent, or a Document parent: the document element's
		// Parent is nil in this tree model.
		if n.Parent == nil {
			panic(b.domExc("NoModificationAllowedError", "Failed to execute 'insertAdjacentHTML' on 'Element': The element has no parent."))
		}
		parent, context = n.Parent, n.Parent
		index = childIndex(parent, n)
	case "afterbegin":
		parent, context, index = n, n, 0
	case "beforeend":
		parent, context, index = n, n, len(n.Children)
	case "afterend":
		if n.Parent == nil {
			panic(b.domExc("NoModificationAllowedError", "Failed to execute 'insertAdjacentHTML' on 'Element': The element has no parent."))
		}
		parent, context = n.Parent, n.Parent
		index = childIndex(parent, n) + 1
	}
	// A non-element context (a DocumentFragment or shadow root
	// parent) parses as in a body element, per the DOM Parsing spec.
	ctxTag := "body"
	if isElementNode(context) {
		ctxTag = context.Tag
	}
	nodes, sheets, err := dom.ParseFragment(ctxTag, text)
	if err != nil {
		nodes, sheets = nil, nil
	}
	if ctxTag == "html" {
		nodes = flattenHeadBody(nodes)
	}
	if cfg != nil {
		nodes, sheets = sanitizeNodes(nodes, cfg)
	}
	// A template's parsed content is still its ordinary children here
	// (ensureContent moves it later), so this reaches those scripts too.
	if !run {
		markFragmentScriptsStarted(nodes)
	}
	for _, child := range nodes {
		child.Parent = parent
	}
	var prevSib, nextSib *dom.Node
	if index > 0 {
		prevSib = parent.Children[index-1]
	}
	if index < len(parent.Children) {
		nextSib = parent.Children[index]
	}
	merged := make([]*dom.Node, 0, len(parent.Children)+len(nodes))
	merged = append(merged, parent.Children[:index]...)
	merged = append(merged, nodes...)
	merged = append(merged, parent.Children[index:]...)
	parent.Children = merged
	b.childListMutating(parent, nodes, nil, prevSib, nextSib)
	if b.document != nil && connectedTo(parent, b.root) {
		for _, t := range sheets {
			b.document.Sheets = append(b.document.Sheets, dom.SheetRef{Text: t})
		}
	}
	if run {
		b.runInsertedScripts(parent, nodes)
	}
}

// flattenHeadBody replaces each head or body root of a fragment
// parsed in an html context (dom.ParseFragment returns it as
// [head, body]) with that root's children, so the result holds the
// parsed content without the two wrapper elements. The lifted
// children are left parentless; the caller sets their new parent.
func flattenHeadBody(nodes []*dom.Node) []*dom.Node {
	out := make([]*dom.Node, 0, len(nodes))
	for _, r := range nodes {
		if r.Tag == "head" || r.Tag == "body" {
			for _, c := range r.Children {
				c.Parent = nil
				out = append(out, c)
			}
			r.Children = nil
			continue
		}
		out = append(out, r)
	}
	return out
}

// markFragmentScriptsStarted sets ScriptStarted on every script
// element in the trees rooted at nodes.
func markFragmentScriptsStarted(nodes []*dom.Node) {
	for _, x := range nodes {
		if x.Tag == "script" {
			x.ScriptStarted = true
		}
		markFragmentScriptsStarted(x.Children)
	}
}
