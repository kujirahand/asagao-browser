package dom

import (
	"strconv"
	"strings"
)

// CanvasBitmapAttr is the attribute under which the scripting layer
// publishes a <canvas> bitmap as a PNG data: URI. Layout treats a canvas
// as an <img> whose source is this value, so every backend draws it with
// the existing image path and a re-layout never loses the picture. The
// attribute is internal: Serialize leaves it out.
const CanvasBitmapAttr = "asagao-canvas-bitmap"

// Default canvas bitmap size in pixels, used when the width or height
// attribute is missing or invalid.
const (
	DefaultCanvasWidth  = 300
	DefaultCanvasHeight = 150
)

// CanvasSize returns the bitmap size of a <canvas> in pixels from its
// width and height attributes. A missing, negative or non-integer value
// falls back to the default (300 x 150), as the HTML standard specifies.
func CanvasSize(n *Node) (w, h int) {
	return canvasDim(n.Attr["width"], DefaultCanvasWidth), canvasDim(n.Attr["height"], DefaultCanvasHeight)
}

func canvasDim(s string, def int) int {
	v, err := strconv.Atoi(strings.Trim(s, " \t\n\r\f"))
	if err != nil || v < 0 {
		return def
	}
	return v
}
