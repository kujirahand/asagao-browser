package giobackend

import (
	"maps"
	"slices"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/loadprofile"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// geometryCache reuses the layout for consecutive JS geometry reads as long
// as the DOM, stylesheets, viewport, fonts and scripting flag are unchanged.
// Compare DOM state on each read so synchronous writes still take effect
// immediately, even before the session marks the job dirty.
type geometryCache struct {
	view      Viewport
	fonts     *text.FontSet
	scripting bool
	sheets    []dom.SheetRef
	tree      *geometryNodeState
	boxes     map[*dom.Node]layout.BoxGeometry
}

func (c *geometryCache) measure(doc *dom.Document, baseDir string, fonts *text.FontSet, view Viewport, _ int64) (map[*dom.Node]layout.BoxGeometry, error) {
	root := dom.RootOf(doc.Body)
	if c.boxes != nil && c.view == view && c.fonts == fonts && c.scripting == doc.ScriptingEnabled &&
		slices.Equal(c.sheets, doc.Sheets) && c.tree.matches(root) {
		loadprofile.Count("geometry.cacheHit")
		return c.boxes, nil
	}
	loadprofile.Count("geometry.cacheMiss")
	boxes := make(map[*dom.Node]layout.BoxGeometry)
	// No frame hook here: this pass only measures the top
	// document's own elements for script geometry, and a frame's
	// content does not change its own box (Issue #819).
	if _, _, err := layoutPageWithBoxes(doc, baseDir, fonts, true, view, boxes, nil); err != nil {
		return nil, err
	}
	*c = geometryCache{view: view, fonts: fonts, scripting: doc.ScriptingEnabled,
		sheets: slices.Clone(doc.Sheets), tree: snapshotGeometryNode(root), boxes: boxes}
	return boxes, nil
}

type geometryNodeState struct {
	node     *dom.Node
	tag      string
	text     string
	attr     map[string]string
	value    *string
	checked  *bool
	selected *bool
	children []*geometryNodeState
}

func snapshotGeometryNode(n *dom.Node) *geometryNodeState {
	if n == nil {
		return nil
	}
	state := &geometryNodeState{node: n, tag: n.Tag, text: n.Text, attr: maps.Clone(n.Attr),
		value: n.FormValue, checked: n.FormChecked, selected: n.FormSelected}
	for _, child := range n.Children {
		state.children = append(state.children, snapshotGeometryNode(child))
	}
	return state
}

func (s *geometryNodeState) matches(n *dom.Node) bool {
	if s == nil || n == nil {
		return s == nil && n == nil
	}
	if s.node != n || s.tag != n.Tag || s.text != n.Text || !maps.Equal(s.attr, n.Attr) ||
		s.value != n.FormValue || s.checked != n.FormChecked || s.selected != n.FormSelected ||
		len(s.children) != len(n.Children) {
		return false
	}
	for i, child := range s.children {
		if !child.matches(n.Children[i]) {
			return false
		}
	}
	return true
}
