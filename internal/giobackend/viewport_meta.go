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
