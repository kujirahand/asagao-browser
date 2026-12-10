package browser

import (
	"math"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	"github.com/kujirahand/asagao-browser/internal/layout"
)

// Rect is an element's layout rectangle in points, in the continuous
// page's coordinate space.
type Rect struct {
	X, Y, Width, Height float64
}

// ElementBox lays the current page out and returns the union of the
// drawing items that belong to n or one of its descendants, plus the
// exact box of a form control. ok is false when the layout produced
// nothing for n (a display:none subtree, a head element, ...), which
// is how "not displayed" is detected.
//
// It must be called on a Tab through Tab.ElementBox, which runs the
// layout inside the session's Sync.
func elementBox(r *giobackend.Renderer, p *giobackend.Parsed, n *dom.Node) (Rect, bool) {
	if r == nil {
		r = giobackend.NewRenderer()
	}
	pages, err := r.LayoutPages(p)
	if err != nil || len(pages) == 0 {
		return Rect{}, false
	}
	path := dom.NodePath(n)
	var out Rect
	found := false
	union := func(x, y, w, h float64) {
		if !found {
			out = Rect{X: x, Y: y, Width: w, Height: h}
			found = true
			return
		}
		x2 := math.Max(out.X+out.Width, x+w)
		y2 := math.Max(out.Y+out.Height, y+h)
		out.X = math.Min(out.X, x)
		out.Y = math.Min(out.Y, y)
		out.Width = x2 - out.X
		out.Height = y2 - out.Y
	}
	for _, page := range pages {
		for _, c := range page.Controls {
			if c.Node == n && c.FontSize != 0 {
				union(c.X, c.Y, c.W, c.H)
			}
		}
		for _, it := range page.Items {
			src := itemSource(it)
			if src.Path == "" {
				continue
			}
			if src.Path != path && !hasPathPrefix(src.Path, path) {
				continue
			}
			if x, y, w, h, ok := itemRect(it); ok {
				union(x, y, w, h)
			}
		}
	}
	return out, found
}

func hasPathPrefix(path, prefix string) bool {
	return len(path) > len(prefix) && path[:len(prefix)] == prefix && path[len(prefix)] == '/'
}

// itemSource returns where in the HTML an item came from; the zero
// value (empty Path) means unknown. Mirrors internal/cli/querycmd.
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

// itemRect is the rectangle an item occupies. Mirrors
// internal/cli/querycmd.
func itemRect(it layout.Item) (x, y, w, h float64, ok bool) {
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
