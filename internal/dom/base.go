package dom

import "strings"

// BaseHref returns the href of the first <base> element that has
// an href attribute, in document order, or "" when the document
// has none. Per the HTML standard only that first element counts,
// even when its href is empty (which resolves to the document URL
// itself); later <base> elements are ignored. The value is
// returned as written: the caller resolves it against the
// document URL.
func (d *Document) BaseHref() string {
	if b := d.baseElement(); b != nil {
		return strings.TrimSpace(b.Attr["href"])
	}
	return ""
}

// BaseTarget returns the target of the first <base> element that
// has a target attribute, in document order, or "" when there is
// none. An explicitly empty target on that first element counts
// (it means _self) and blocks later <base> elements, as in the
// HTML standard.
func (d *Document) BaseTarget() string {
	root := d.root()
	var found string
	walkElements(root, func(n *Node) bool {
		if n.Tag == "base" {
			if v, ok := n.Attr["target"]; ok {
				found = strings.TrimSpace(v)
				return false
			}
		}
		return true
	})
	return found
}

func (d *Document) baseElement() *Node {
	var found *Node
	walkElements(d.root(), func(n *Node) bool {
		if n.Tag == "base" {
			if _, ok := n.Attr["href"]; ok {
				found = n
				return false
			}
		}
		return true
	})
	return found
}

// InPageFrameTarget reports whether target names an <iframe> or <frame>
// in this document: it is not empty, not a reserved name (_self, _parent,
// _top, _blank), and an iframe/frame element carries that name attribute.
// A navigation aimed at such a target belongs to the frame, never to the
// top-level page.
func (d *Document) InPageFrameTarget(target string) bool {
	target = strings.TrimSpace(target)
	switch strings.ToLower(target) {
	case "", "_self", "_parent", "_top", "_blank":
		return false
	}
	found := false
	walkElements(d.root(), func(n *Node) bool {
		if (n.Tag == "iframe" || n.Tag == "frame") && n.Attr["name"] == target {
			found = true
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
