package giobackend

import (
	"math"
	"strconv"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// maxMetaViewportWidth caps the layout width a meta viewport may ask
// for (CSS px). Real pages stay far below this; the cap keeps a bogus
// or hostile value from exploding the layout.
const maxMetaViewportWidth = 100000

// metaViewportWidth returns the width (CSS px) requested by the
// document's <meta name="viewport" content="width=N">, or 0 when there
// is none (Issue #756). Declarations are scanned in document order and
// the last valid numeric width wins, as in browsers; device-width and
// values that are not plain finite numbers are ignored.
func metaViewportWidth(doc *dom.Document) float64 {
	if doc == nil || doc.Body == nil {
		return 0
	}
	root := doc.Body
	for root.Parent != nil && !root.Parent.IsText() {
		root = root.Parent
	}
	w := 0.0
	collectViewportWidth(root, &w)
	return w
}

func collectViewportWidth(n *dom.Node, w *float64) {
	if n.Tag == "meta" && strings.EqualFold(strings.TrimSpace(n.Attr["name"]), "viewport") {
		if v := parseViewportWidth(n.Attr["content"]); v > 0 {
			*w = v
		}
	}
	for _, c := range n.Children {
		collectViewportWidth(c, w)
	}
}

// effectiveViewport widens v to the document's meta viewport width when
// that is larger than the window (Issue #791). The visible area is then
// scaled up by the same factor, so a fixed-width page is laid out at its
// designed width instead of being clipped, and innerWidth/innerHeight
// stay consistent with what is shown. A zero-width viewport (the A4
// conversion path) and narrower or absent meta widths leave v unchanged.
func effectiveViewport(doc *dom.Document, v Viewport) Viewport {
	if v.Width <= 0 {
		return v
	}
	mw := metaViewportWidth(doc)
	if mw <= v.Width {
		return v
	}
	scale := mw / v.Width
	v.Width = mw
	if v.Height > 0 {
		v.Height *= scale
	}
	return v
}

// EffectiveViewport returns v adjusted for p's meta viewport width (see
// effectiveViewport). The viewer compares and applies this value so the
// window width alone does not trigger repeated relayouts (Issue #791).
func (p *Parsed) EffectiveViewport(v Viewport) Viewport {
	if p == nil || p.Doc == nil {
		return v
	}
	return effectiveViewport(p.Doc, v.normalized())
}

// parseViewportWidth reads the width keys of a viewport content string
// and returns the last one that is a plain finite number in range.
func parseViewportWidth(content string) float64 {
	w := 0.0
	for _, part := range strings.Split(content, ",") {
		key, val, ok := strings.Cut(part, "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), "width") {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > maxMetaViewportWidth {
			continue
		}
		w = v
	}
	return w
}
