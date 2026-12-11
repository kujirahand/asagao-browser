//go:build asagao_js

package scripting

import (
	"strings"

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
// browsers mark them already-started, and the issue asks for the
// same behavior, so b.scriptHook is deliberately not called.
func insertAdjacentHTML(vm *jswani.Runtime, b *docBinding, n *dom.Node, position, text string) {
	switch strings.ToLower(position) {
	case "beforebegin", "afterbegin", "beforeend", "afterend":
	default:
		panic(vm.NewTypeError("insertAdjacentHTML: invalid position " + position))
	}
	var parent, context *dom.Node
	var index int
	switch strings.ToLower(position) {
	case "beforebegin":
		if n.Parent == nil {
			return
		}
		parent, context = n.Parent, n.Parent
		index = childIndex(parent, n)
	case "afterbegin":
		parent, context, index = n, n, 0
	case "beforeend":
		parent, context, index = n, n, len(n.Children)
	case "afterend":
		if n.Parent == nil {
			return
		}
		parent, context = n.Parent, n.Parent
		index = childIndex(parent, n) + 1
	}
	nodes, sheets, err := dom.ParseFragment(context.Tag, text)
	if err != nil {
		nodes, sheets = nil, nil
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
}
