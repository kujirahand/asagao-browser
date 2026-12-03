package dom

import (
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
// width and height attributes, parsed with the HTML standard's rules for
// non-negative integers: leading whitespace and a '+' sign are skipped,
// the leading run of digits is the value, and trailing characters are
// ignored ("300px" is 300, "100.5" is 100). A missing value, a negative
// value or one with no digits falls back to the default (300 x 150).
func CanvasSize(n *Node) (w, h int) {
	return canvasDim(n.Attr["width"], DefaultCanvasWidth), canvasDim(n.Attr["height"], DefaultCanvasHeight)
}

func canvasDim(s string, def int) int {
	s = strings.TrimLeft(s, " \t\n\r\f")
	s = strings.TrimPrefix(s, "+")
	if strings.HasPrefix(s, "-") {
		return def
	}
	v, digits := 0, 0
	for ; digits < len(s); digits++ {
		c := s[digits]
		if c < '0' || c > '9' {
			break
		}
		if v < 1<<31 {
			v = v*10 + int(c-'0')
		}
	}
	if digits == 0 {
		return def
	}
	return v
}
