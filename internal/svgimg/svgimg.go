// Package svgimg adds basic SVG support to the image pipeline:
// detecting SVG documents, reading their intrinsic size, and
// rasterizing them with oksvg/rasterx so the rest of the engine
// can treat an SVG like any other raster image.
//
// Only the <img> / background-image path is covered (an SVG file
// referenced by URL), not inline <svg> elements. Advanced SVG
// features (filters, masks, animation) are limited by the
// rasterizer. oksvg itself draws neither <text> nor <image>, so
// Rasterize paints them over its output with the engine's own fonts
// and image decoders (overlay.go): <text> / <tspan> in a basic
// style subset, and <image> with a data: URI. Elements with a
// transform attribute and external image references are skipped.
package svgimg

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

// Scan states for scanToSVG.
const (
	scanNotSVG = iota
	scanFound
	scanNeedMore // data ended inside the prolog; more bytes could decide
)

// scanToSVG skips an optional BOM, whitespace, the XML prolog,
// comments and the DOCTYPE, and reports where the root <svg tag
// starts. It is shared by IsSVG, CouldBeSVG and rootAttrs so all
// three agree on what the root element is (a "<svg" inside a
// comment is not the root).
func scanToSVG(data []byte) (int, int) {
	i := 0
	if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		i = 3
	}
	for {
		for i < len(data) && (data[i] == ' ' || data[i] == '\t' || data[i] == '\r' || data[i] == '\n') {
			i++
		}
		if i >= len(data) {
			return 0, scanNeedMore
		}
		rest := data[i:]
		switch {
		case bytes.HasPrefix(rest, []byte("<?")):
			j := bytes.Index(rest, []byte("?>"))
			if j < 0 {
				return 0, scanNeedMore
			}
			i += j + 2
		case bytes.HasPrefix(rest, []byte("<!--")):
			j := bytes.Index(rest, []byte("-->"))
			if j < 0 {
				return 0, scanNeedMore
			}
			i += j + 3
		case bytes.HasPrefix(rest, []byte("<!")):
			// DOCTYPE, possibly with an [ ... ] internal subset.
			depth := 0
			k := 0
			closed := false
			for k < len(rest) {
				switch rest[k] {
				case '[':
					depth++
				case ']':
					depth--
				case '>':
					if depth <= 0 {
						closed = true
					}
				}
				k++
				if closed {
					break
				}
			}
			if !closed {
				return 0, scanNeedMore
			}
			i += k
		case hasSVGTag(rest):
			return i, scanFound
		default:
			if isPrologPrefix(rest) {
				return 0, scanNeedMore
			}
			return 0, scanNotSVG
		}
	}
}

// isPrologPrefix reports whether rest is a strict prefix of one
// of the constructs scanToSVG skips or of the <svg tag itself,
// i.e. more bytes could still make it an SVG.
func isPrologPrefix(rest []byte) bool {
	for _, p := range []string{"<?", "<!--", "<!", "<svg"} {
		if len(rest) <= len(p) && strings.HasPrefix(p, string(rest)) {
			return true
		}
	}
	return false
}

// IsSVG reports whether data is an SVG document: an optional
// BOM, XML prolog, comments and DOCTYPE, then an <svg> root
// element.
func IsSVG(data []byte) bool {
	_, state := scanToSVG(data)
	return state == scanFound
}

// CouldBeSVG reports whether data is an SVG or a prefix that
// could still become one (it ends inside the prolog). Callers
// reading a stream use it to decide whether to read more before
// giving up on SVG detection.
func CouldBeSVG(data []byte) bool {
	_, state := scanToSVG(data)
	return state != scanNotSVG
}

func hasSVGTag(data []byte) bool {
	if len(data) < 5 || string(data[:4]) != "<svg" {
		return false
	}
	switch data[4] {
	case ' ', '\t', '\n', '\r', '>', '/':
		return true
	}
	return false
}

// rootAttrs extracts the attributes of the root <svg> tag.
func rootAttrs(data []byte) (map[string]string, bool) {
	i, state := scanToSVG(data)
	if state != scanFound {
		return nil, false
	}
	rest := data[i+4:]
	// Scan to the tag's '>' respecting quoted attribute values.
	end := -1
	var quote byte
	for j := 0; j < len(rest); j++ {
		c := rest[j]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '>':
			end = j
		}
		if end >= 0 {
			break
		}
	}
	if end < 0 {
		return nil, false
	}
	tag := string(rest[:end])
	attrs := map[string]string{}
	for len(tag) > 0 {
		tag = strings.TrimLeft(tag, " \t\r\n/")
		if tag == "" {
			break
		}
		eq := strings.IndexByte(tag, '=')
		if eq < 0 {
			break
		}
		name := strings.TrimSpace(tag[:eq])
		tag = strings.TrimLeft(tag[eq+1:], " \t\r\n")
		if tag == "" {
			break
		}
		q := tag[0]
		if q != '"' && q != '\'' {
			// Unquoted value: runs to whitespace.
			sp := strings.IndexAny(tag, " \t\r\n")
			if sp < 0 {
				sp = len(tag)
			}
			attrs[name] = tag[:sp]
			tag = tag[sp:]
			continue
		}
		close := strings.IndexByte(tag[1:], q)
		if close < 0 {
			return nil, false
		}
		attrs[name] = tag[1 : 1+close]
		tag = tag[1+close+1:]
	}
	return attrs, true
}

// length parses an SVG length into px. Percentages resolve
// against pctBase (the viewBox size — the spec resolves them
// against the viewport, which an intrinsic-size query does not
// have); a percentage with no base is not absolute. NaN and Inf,
// which strconv.ParseFloat accepts, are rejected.
func length(s string, pctBase float64) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if strings.HasSuffix(s, "%") {
		if pctBase <= 0 {
			return 0, false
		}
		v, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		if err != nil || v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		return v / 100 * pctBase, true
	}
	unit := ""
	for _, u := range []string{"px", "pt", "in", "mm", "cm", "em", "ex", "rem"} {
		if strings.HasSuffix(s, u) {
			unit = u
			s = strings.TrimSuffix(s, u)
			break
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	switch unit {
	case "", "px":
		return v, true
	case "pt":
		return v * 96 / 72, true
	case "in":
		return v * 96, true
	case "mm":
		return v * 96 / 25.4, true
	case "cm":
		return v * 96 / 2.54, true
	}
	return 0, false // em/ex/rem need font metrics; unsupported
}

// ParseViewBox parses a viewBox attribute value the way Config
// does: four numbers whose width and height are positive and
// finite. ok is false for anything else, including the compact
// sign-separated forms the plain field split cannot read.
func ParseViewBox(v string) (w, h float64, ok bool) {
	parts := strings.Fields(strings.ReplaceAll(v, ",", " "))
	if len(parts) != 4 {
		return 0, 0, false
	}
	var n [4]float64
	for i, p := range parts {
		f, err := strconv.ParseFloat(p, 64)
		if err != nil {
			return 0, 0, false
		}
		n[i] = f
	}
	if !(n[2] > 0) || !(n[3] > 0) || math.IsInf(n[2], 0) || math.IsInf(n[3], 0) {
		return 0, 0, false
	}
	return n[2], n[3], true
}

// HasExplicitSize reports whether the SVG's intrinsic size comes
// from its own width/height attributes or its viewBox, following
// the same rules as Config, rather than from the CSS default of
// 300x150 that Config falls back to.
func HasExplicitSize(data []byte) bool {
	attrs, found := rootAttrs(data)
	if !found {
		return false
	}
	var vbW float64
	if vb, present := attrs["viewBox"]; present {
		vbW, _, _ = ParseViewBox(vb)
	}
	_, hasW := length(attrs["width"], vbW)
	_, hasH := length(attrs["height"], vbW)
	return hasW || hasH || vbW > 0
}

// Config returns the intrinsic size of the SVG in px, following
// the replaced-element sizing rules: absolute width/height win,
// a single absolute side derives the other from the viewBox
// ratio, a lone viewBox gives its own size, and with neither the
// CSS default of 300x150 applies.
func Config(data []byte) (w, h int, ok bool) {
	attrs, found := rootAttrs(data)
	if !found {
		return 0, 0, false
	}
	var vbW, vbH float64
	if vb, present := attrs["viewBox"]; present {
		vbW, vbH, _ = ParseViewBox(vb)
	}
	wA, hasW := length(attrs["width"], vbW)
	hA, hasH := length(attrs["height"], vbH)
	var fw, fh float64
	switch {
	case hasW && hasH:
		fw, fh = wA, hA
	case hasW && vbW > 0:
		fw, fh = wA, wA*vbH/vbW
	case hasH && vbW > 0:
		fw, fh = hA*vbW/vbH, hA
	case hasW:
		fw, fh = wA, wA/2
	case hasH:
		fw, fh = hA*2, hA
	case vbW > 0:
		fw, fh = vbW, vbH
	default:
		fw, fh = 300, 150
	}
	w = int(fw + 0.5)
	h = int(fh + 0.5)
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return w, h, true
}

// Raster size limits for Rasterize and Decode. They match the
// image limits the rest of the engine applies before decoding
// (maxImageDim / maxImagePixels in internal/layout, internal/render,
// internal/raster and internal/svgout), and they live here so every
// caller of this package — including ones that never check the size
// themselves, such as the linter — is protected from an SVG whose
// declared size would allocate gigabytes.
const (
	MaxDim    = 8192
	MaxPixels = 33000000
)

// checkRasterSize reports whether a w x h raster stays within
// MaxDim / MaxPixels. The product is computed in int64 so a hostile
// size cannot overflow it past the check.
func checkRasterSize(w, h int) error {
	if w < 1 || h < 1 {
		return errors.New("svgimg: invalid raster size")
	}
	if w > MaxDim || h > MaxDim || int64(w)*int64(h) > MaxPixels {
		return fmt.Errorf("svgimg: raster size %dx%d exceeds the limit of %d px a side and %d px in total", w, h, MaxDim, MaxPixels)
	}
	return nil
}

// Rasterize draws the SVG into a new RGBA image of w x h px.
// The SVG's viewBox (or its own width/height) is scaled to fill
// the target, matching how an <img> box is filled. A panic from
// the rasterizer on hostile input is reported as an error so one
// bad image cannot abort a whole conversion.
func Rasterize(data []byte, w, h int) (img *image.RGBA, err error) {
	return rasterize(data, w, h, 0)
}

// rasterize is Rasterize with the nesting depth of SVG <image> elements,
// which bounds the recursion of drawOverlay.
func rasterize(data []byte, w, h, depth int) (img *image.RGBA, err error) {
	if err := checkRasterSize(w, h); err != nil {
		return nil, err
	}
	defer func() {
		if r := recover(); r != nil {
			img = nil
			err = fmt.Errorf("svgimg: rasterizer panic: %v", r)
		}
	}()
	// Issue #756: oksvg cannot read arc flags packed without separators
	// ("a20 20 0 0020 20"), so normalize path data before parsing.
	icon, err := oksvg.ReadIconStream(bytes.NewReader(normalizeSVGPaths(data)))
	if err != nil {
		return nil, err
	}
	icon.SetTarget(0, 0, float64(w), float64(h))
	img = image.NewRGBA(image.Rect(0, 0, w, h))
	scanner := rasterx.NewScannerGV(w, h, img, img.Bounds())
	dasher := rasterx.NewDasher(w, h, scanner)
	icon.Draw(dasher, 1.0)
	// oksvg skips <text> and <image>; paint them over its output.
	drawOverlay(img, data, depth)
	return img, nil
}

// Decode rasterizes the SVG at its intrinsic size, mirroring
// image.Decode for callers that do not pick a size.
func Decode(data []byte) (image.Image, error) {
	w, h, ok := Config(data)
	if !ok {
		return nil, errors.New("svgimg: cannot read the SVG size")
	}
	return Rasterize(data, w, h)
}

// ConfigOf returns the pixel size of an image in any format the
// engine supports: SVG via Config, raster formats via
// image.DecodeConfig. It is the SVG-aware replacement for calling
// image.DecodeConfig directly.
func ConfigOf(data []byte) (int, int, bool) {
	w, h, err := ConfigOfErr(data)
	return w, h, err == nil
}

// ConfigOfErr is ConfigOf with the underlying error, for callers
// that report why an image was rejected.
func ConfigOfErr(data []byte) (int, int, error) {
	if IsSVG(data) {
		w, h, ok := Config(data)
		if !ok {
			return 0, 0, errors.New("svgimg: cannot parse the root <svg> element")
		}
		return w, h, nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, 0, errors.New("svgimg: image has no size")
	}
	return cfg.Width, cfg.Height, nil
}

// DecodeOf decodes an image in any supported format: SVG is
// rasterized at its intrinsic size, raster formats go through
// image.Decode. It is the SVG-aware replacement for image.Decode.
func DecodeOf(data []byte) (image.Image, error) {
	if IsSVG(data) {
		return Decode(data)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}
