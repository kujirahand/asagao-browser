package giobackend

import (
	"math"
	"sort"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/layout"
)

// ElementBox is the union of the drawing items of one element on one
// page, in page points (Issue #286). The viewer uses the boxes to
// hit-test pointer input against ordinary elements, which have no
// dedicated click target the way links and form controls do.
type ElementBox struct {
	Node       *dom.Node
	Page       int
	X, Y, W, H float64
}

// Contains reports whether the page point (x, y) lies in the box.
func (b ElementBox) Contains(x, y float64) bool {
	return x >= b.X && x < b.X+b.W && y >= b.Y && y < b.Y+b.H
}

// ElementBoxes returns one box per (element, page) pair that layout
// produced at least one item for, in document order. An item belongs
// to the element its source path names; a container's box is the
// union of its own items only (descendants have their own boxes),
// because layout traces each item to the element that produced it.
// Form controls also contribute their control rectangle, since their
// drawing items are not traced back to the element. When the
// Document was built by LayoutRecordingBoxes, the recorded border
// box replaces the item-derived one where both exist.
func (d *Document) ElementBoxes() []ElementBox {
	if d == nil || d.DOM == nil || d.DOM.Body == nil {
		return nil
	}
	byPath := map[string]*dom.Node{}
	var order []*dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n.IsText() {
			return
		}
		byPath[dom.NodePath(n)] = n
		order = append(order, n)
		for _, c := range n.Children {
			walk(c)
		}
	}
	root := d.DOM.Body
	for root.Parent != nil {
		root = root.Parent
	}
	walk(root)

	type key struct {
		n    *dom.Node
		page int
	}
	boxes := map[key]*ElementBox{}
	add := func(n *dom.Node, page int, x, y, w, h float64) {
		k := key{n, page}
		b := boxes[k]
		if b == nil {
			boxes[k] = &ElementBox{Node: n, Page: page, X: x, Y: y, W: w, H: h}
			return
		}
		x1, y1 := math.Min(b.X, x), math.Min(b.Y, y)
		x2, y2 := math.Max(b.X+b.W, x+w), math.Max(b.Y+b.H, y+h)
		b.X, b.Y, b.W, b.H = x1, y1, x2-x1, y2-y1
	}
	for pi, p := range d.Pages {
		for _, it := range p.items {
			src := itemSource(it)
			if src.Path == "" {
				continue
			}
			n := byPath[src.Path]
			if n == nil {
				continue
			}
			x, y, w, h, ok := itemRectOf(it)
			if !ok || w <= 0 || h <= 0 {
				continue
			}
			add(n, pi, x, y, w, h)
		}
		// Form controls are drawn from the page's control geometry,
		// not from items traced to the element (a checkbox's frame
		// carries no source), so merge the control rectangles in:
		// without them a control has no box to hit-test against.
		for _, c := range p.Controls {
			if c.Node == nil || c.W <= 0 || c.H <= 0 {
				continue
			}
			add(c.Node, pi, c.X, c.Y, c.W, c.H)
		}
	}
	// Recorded border boxes (LayoutRecordingBoxes) are the truth
	// for elements the layout measured: they cover padding and
	// borders, which no item traces back to the element. They are
	// in continuous coordinates, so they only apply to the
	// single-page (continuous) documents the viewer shows.
	if d.boxes != nil && len(d.Pages) == 1 {
		for n, g := range d.boxes {
			if g.Width <= 0 || g.Height <= 0 {
				continue
			}
			boxes[key{n, 0}] = &ElementBox{Node: n, Page: 0,
				X: g.X, Y: g.Y, W: g.Width, H: g.Height}
		}
	}
	var out []ElementBox
	for _, n := range order {
		for pi := range d.Pages {
			if b := boxes[key{n, pi}]; b != nil {
				out = append(out, *b)
			}
		}
	}
	if d.styles != nil {
		idx := make(map[*dom.Node]int, len(order))
		for i, n := range order {
			idx[n] = i
		}
		keys := make(map[*dom.Node][]paintSeg, len(order))
		keyOf := func(n *dom.Node) []paintSeg {
			k, ok := keys[n]
			if !ok {
				k = elementPaintKey(d.styles, idx, n)
				keys[n] = k
			}
			return k
		}
		sort.SliceStable(out, func(i, j int) bool {
			return paintKeyLess(keyOf(out[i].Node), keyOf(out[j].Node))
		})
	}
	return out
}

// paintSeg is one segment of a hierarchical paint key: a paint layer
// (0 negative z-index, 1 in-flow, 2 positioned z-index auto/0, 3
// positive z-index), the z-index within that layer, and the
// document-order index of the stacking context root as a tie-breaker.
type paintSeg struct{ layer, z, seq int }

// zIndexItem mirrors layout's: z-index applies to flex and grid
// items regardless of position, so a static child of a flex or grid
// container with an integer z-index takes part in z-ordering.
func zIndexItem(styles *css.Computed, n *dom.Node, st *css.Style) bool {
	if st.Position != "static" {
		return false
	}
	p := n.Parent
	if p == nil || p.IsText() {
		return false
	}
	pst := styles.Style(p)
	if pst == nil {
		return false
	}
	switch pst.Display {
	case "flex", "inline-flex", "grid":
		return true
	}
	return false
}

// elementPaintKey builds the hierarchical paint key of n, mirroring
// layout.primPaintKey: each ancestor (or n itself) that is positioned
// with an integer z-index — or a flex/grid item with one — is a
// stacking context and adds one segment, outermost first; unless n
// is itself a context root, a final local segment places it inside
// its innermost context. order maps elements to document-order
// indices.
func elementPaintKey(styles *css.Computed, order map[*dom.Node]int, n *dom.Node) []paintSeg {
	var ctx []paintSeg // innermost first
	local := paintSeg{1, 0, 0}
	isRoot := false
	for m := n; m != nil; m = m.Parent {
		if m.IsText() {
			continue
		}
		st := styles.Style(m)
		if st == nil {
			continue
		}
		if st.Position == "static" && !zIndexItem(styles, m, st) {
			continue
		}
		if st.ZIndexAuto {
			if st.Position != "static" && len(ctx) == 0 && local.layer != 2 {
				local = paintSeg{2, 0, 0}
			}
			continue
		}
		if m == n {
			isRoot = true
		}
		switch {
		case st.ZIndex < 0:
			ctx = append(ctx, paintSeg{0, st.ZIndex, order[m]})
		case st.ZIndex > 0:
			ctx = append(ctx, paintSeg{3, st.ZIndex, order[m]})
		default:
			ctx = append(ctx, paintSeg{2, 0, order[m]})
		}
	}
	key := make([]paintSeg, 0, len(ctx)+1)
	for i := len(ctx) - 1; i >= 0; i-- {
		key = append(key, ctx[i])
	}
	if !isRoot {
		key = append(key, local)
	}
	return key
}

// paintKeyLess orders two keys lexicographically by layer, z and seq;
// a key that is a prefix of the other sorts first.
func paintKeyLess(a, b []paintSeg) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i].layer != b[i].layer {
			return a[i].layer < b[i].layer
		}
		if a[i].z != b[i].z {
			return a[i].z < b[i].z
		}
		if a[i].seq != b[i].seq {
			return a[i].seq < b[i].seq
		}
	}
	return len(a) < len(b)
}

// itemSource returns the source of a layout item (the same switch
// the query command uses).
func itemSource(it layout.Item) layout.ItemSource {
	switch it := it.(type) {
	case layout.TextItem:
		return it.Source
	case layout.RectItem:
		return it.Source
	case layout.LineItem:
		return it.Source
	case layout.ImageItem:
		return it.Source
	case layout.BackgroundImageItem:
		return it.Source
	case layout.GradientItem:
		return it.Source
	case layout.ClipItem:
		return it.Source
	}
	return layout.ItemSource{}
}

// itemRectOf returns the rectangle a layout item occupies. A text
// item's box is approximated from its baseline, font size and the
// advance of its runes, like the query command's itemRect.
func itemRectOf(it layout.Item) (x, y, w, h float64, ok bool) {
	switch it := it.(type) {
	case layout.TextItem:
		w = 0
		if it.Face != nil {
			for _, r := range it.Text {
				w += it.Face.Advance(r, it.Size)
			}
		}
		return it.X, it.Y - 0.88*it.Size, w, it.Size, true
	case layout.RectItem:
		return it.X, it.Y, it.W, it.H, true
	case layout.LineItem:
		return math.Min(it.X1, it.X2), math.Min(it.Y1, it.Y2),
			math.Abs(it.X2-it.X1) + it.LineWidth, math.Abs(it.Y2-it.Y1) + it.LineWidth, true
	case layout.ImageItem:
		return it.X, it.Y, it.W, it.H, true
	case layout.BackgroundImageItem:
		return it.X, it.Y, it.W, it.H, true
	case layout.GradientItem:
		return it.X, it.Y, it.W, it.H, true
	case layout.ClipItem:
		if it.End {
			return 0, 0, 0, 0, false
		}
		return it.X, it.Y, it.W, it.H, true
	}
	return 0, 0, 0, 0, false
}
