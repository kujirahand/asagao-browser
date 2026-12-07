package form

import (
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Labelable reports whether n can be the target of a <label>: input (except
// type=hidden), select, textarea and button.
func Labelable(n *dom.Node) bool {
	switch n.Tag {
	case "select", "textarea", "button":
		return true
	case "input":
		return strings.ToLower(strings.TrimSpace(n.Attr["type"])) != "hidden"
	}
	return false
}

// LabeledControl returns the control a <label> operates, or nil. With a for
// attribute (even an empty one) only the element under root whose id matches
// is a candidate, and it must be labelable; there is no fallback to the
// descendant rule (per the HTML spec). Without for, it is the first labelable
// descendant of the label in document order.
//
// This duplicates labelTarget in internal/viewer/form.go; the viewer keeps
// its own copy for now.
func LabeledControl(root, label *dom.Node) *dom.Node {
	if label == nil {
		return nil
	}
	if id, hasFor := label.Attr["for"]; hasFor {
		if id == "" || root == nil {
			return nil
		}
		found := findByID(root, id)
		if found != nil && Labelable(found) {
			return found
		}
		return nil
	}
	return firstLabelable(label)
}

func firstLabelable(n *dom.Node) *dom.Node {
	for _, c := range n.Children {
		if c.IsText() {
			continue
		}
		if Labelable(c) {
			return c
		}
		if r := firstLabelable(c); r != nil {
			return r
		}
	}
	return nil
}
