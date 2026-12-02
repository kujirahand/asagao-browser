// Package svgimg adds basic SVG support to the image pipeline:
// detecting SVG documents, reading their intrinsic size, and
// rasterizing them with oksvg/rasterx so the rest of the engine
// can treat an SVG like any other raster image.
//
// Only the <img> / background-image path is covered (an SVG file
// referenced by URL), not inline <svg> elements. Advanced SVG
// features (filters, masks, animation) are limited by the
// rasterizer, and <text> is drawn only when the rasterizer has
// fonts, which this package does not provide — text in an SVG is
// skipped.
package svgimg

import (
	"bytes"
	"errors"
	"image"
	"strconv"
	"strings"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

// IsSVG reports whether data looks like an SVG document: an
// optional BOM, XML prolog, comments and DOCTYPE, then an <svg>
// root element.
func IsSVG(data []byte) bool {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	for {
		data = trimSpace(data)
		switch {
		case bytes.HasPrefix(data, []byte("<?")):
			i := bytes.Index(data, []byte("?>"))
			if i < 0 {
				return false
			}
			data = data[i+2:]
		case bytes.HasPrefix(data, []byte("<!--")):
			i := bytes.Index(data, []byte("-->"))
			if i < 0 {
				return false
			}
			data = data[i+3:]
		case bytes.HasPrefix(data, []byte("<!")):
			// DOCTYPE, possibly with an [ ... ] internal subset.
			i := 0
			depth := 0
			for i < len(data) {
				switch data[i] {
				case '[':
					depth++
				case ']':
					depth--
				case '>':
					if depth <= 0 {
						goto doctypeDone
					}
				}
				i++
			}
			return false
		doctypeDone:
			data = data[i+1:]
		default:
			return hasSVGTag(data)
		}
	}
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

func trimSpace(b []byte) []byte {
	return bytes.TrimLeft(b, " \t\r\n")
}

// rootAttrs extracts the attributes of the root <svg> tag.
func rootAttrs(data []byte) (map[string]string, bool) {
	i := bytes.Index(data, []byte("<svg"))
	if i < 0 {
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
		tag = tag[eq+1:]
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
// against pctBase; a percentage with no base is not absolute.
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
		if err != nil || v < 0 {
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
	if err != nil || v < 0 {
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
		parts := strings.Fields(strings.ReplaceAll(vb, ",", " "))
		if len(parts) == 4 {
			minX, e1 := strconv.ParseFloat(parts[0], 64)
			minY, e2 := strconv.ParseFloat(parts[1], 64)
			w2, e3 := strconv.ParseFloat(parts[2], 64)
			h2, e4 := strconv.ParseFloat(parts[3], 64)
			if e1 == nil && e2 == nil && e3 == nil && e4 == nil && w2 > 0 && h2 > 0 {
				_ = minX
				_ = minY
				vbW, vbH = w2, h2
			}
		}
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

// Rasterize draws the SVG into a new RGBA image of w x h px.
// The SVG's viewBox (or its own width/height) is scaled to fill
// the target, matching how an <img> box is filled.
func Rasterize(data []byte, w, h int) (*image.RGBA, error) {
	if w < 1 || h < 1 {
		return nil, errors.New("svgimg: invalid raster size")
	}
	icon, err := oksvg.ReadIconStream(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	icon.SetTarget(0, 0, float64(w), float64(h))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	scanner := rasterx.NewScannerGV(w, h, img, img.Bounds())
	dasher := rasterx.NewDasher(w, h, scanner)
	icon.Draw(dasher, 1.0)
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
	if IsSVG(data) {
		return Config(data)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, 0, false
	}
	return cfg.Width, cfg.Height, true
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
