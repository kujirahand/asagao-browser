package dom

import "strings"

// PlaintextEditingHost reports whether n explicitly opts into plaintext editing.
func PlaintextEditingHost(n *Node) bool {
	return n != nil && strings.EqualFold(n.Attr["contenteditable"], "plaintext-only")
}

// PlaintextEditor reports whether n is a plaintext editing host whose content
// can be presented by a plain text editor without replacing element children.
func PlaintextEditor(n *Node) bool {
	if !PlaintextEditingHost(n) {
		return false
	}
	for _, child := range n.Children {
		if !child.IsText() {
			return false
		}
	}
	return true
}

// SetTextContent replaces the contents of n with text.
func SetTextContent(n *Node, text string) {
	if n.IsText() {
		n.Text = text
		return
	}
	for _, child := range n.Children {
		child.Parent = nil
	}
	n.Children = nil
	if text != "" {
		n.Children = []*Node{{Text: text, Parent: n}}
	}
}
