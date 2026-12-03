package dom

import "strings"

// BaseHref returns the href of the first <base> element with a
// non-empty href, in document order, or "" when the document has
// none. Per the HTML standard only that first element counts; later
// <base> elements are ignored. The value is returned as written: the
// caller resolves it against the document URL.
func (d *Document) BaseHref() string {
	if b := d.baseElement(); b != nil {
		return strings.TrimSpace(b.Attr["href"])
	}
	return ""
}

// BaseTarget returns the target of the first <base> element with a
// non-empty target, in document order, or "" when there is none.
func (d *Document) BaseTarget() string {
	root := d.root()
	var found string
	walkElements(root, func(n *Node) bool {
		if n.Tag == "base" && strings.TrimSpace(n.Attr["target"]) != "" {
			found = strings.TrimSpace(n.Attr["target"])
			return false
		}
		return true
	})
	return found
}

func (d *Document) baseElement() *Node {
	var found *Node
	walkElements(d.root(), func(n *Node) bool {
		if n.Tag == "base" && strings.TrimSpace(n.Attr["href"]) != "" {
			found = n
			return false
		}
		return true
	})
	return found
}

// root climbs from Body to the topmost node of the tree.
func (d *Document) root() *Node {
	n := d.Body
	if n == nil {
		return nil
	}
	for n.Parent != nil {
		n = n.Parent
	}
	return n
}

// walkElements visits element nodes in document order (preorder)
// until fn returns false, which stops the whole walk.
func walkElements(n *Node, fn func(*Node) bool) bool {
	if n == nil {
		return true
	}
	if !n.IsText() && !fn(n) {
		return false
	}
	for _, c := range n.Children {
		if !walkElements(c, fn) {
			return false
		}
	}
	return true
}
