// Package svgout draws laid-out pages as SVG documents. It is the vector
// counterpart of package raster: the same layout.Item list goes in, one SVG
// string per page comes out.
//
// Limits: the page background is always white (the document's canvas color is
// not resolved here), and color emoji are not drawn as bitmaps; they go
// through the ordinary glyph path like any other character.
package svgout

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/datauri"
	"github.com/kujirahand/asagao-browser/internal/filex"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/svgimg"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// Text modes for Options.TextMode.
const (
	// TextModeText writes the string as a <text> element (selectable and
	// searchable, but the glyphs depend on the viewer's fonts).
	TextModeText = "text"
	// TextModeOutline writes the glyph outlines as <path> elements, so the
	// picture looks the same everywhere.
	TextModeOutline = "outline"
)

// Options configures Render.
type Options struct {
	// TextMode is TextModeText (the default, also for "") or TextModeOutline.
	TextMode string
	// Debug wraps every item in a <g> carrying data-item-index and
	// data-item-type (plus data-text for text), so a picture can be mapped
	// back to the item list.
	Debug bool
}

// Image limits; larger images are skipped. Keep in sync with internal/raster.
const (
	maxImageDim    = 8192
	maxImagePixels = 33000000
	// maxTotalImagePixels bounds the decoded pixels of all images in one
	// Render call, as in internal/raster. Note the output still repeats an
	// image's data URI at each use; the budget bounds decoding work and the
	// size one distinct image can contribute per display size, not the
	// number of uses.
	maxTotalImagePixels = 100_000_000
	maxImageFileSize    = 64 << 20
	// maxSVGRasterSide caps the side of a rasterized input SVG image.
	maxSVGRasterSide = 2048
)

// kappa is the cubic Bezier constant for a quarter ellipse.
const kappa = 0.5522847498307936

// Render draws pages as SVG, one document per page, sized to the page in
// points. Image files are resolved against the directory each item names and
// confined to rootDir unless allowExternal is set, like package raster.
func Render(pages []*layout.Page, fonts *text.FontSet, rootDir string, allowExternal bool, opts Options) ([][]byte, error) {
	switch opts.TextMode {
	case "", TextModeText, TextModeOutline:
	default:
		return nil, fmt.Errorf("svgout: unknown text mode %q (want %s or %s)", opts.TextMode, TextModeText, TextModeOutline)
	}
	r := &renderer{
		fonts:         fonts,
		rootDir:       rootDir,
		allowExternal: allowExternal,
		opts:          opts,
		glyphs:        map[glyphKey][]text.Segment{},
		images:        map[string]string{},
	}
	out := make([][]byte, 0, len(pages))
	for _, p := range pages {
		if !(p.Width > 0) || !(p.Height > 0) || math.IsInf(p.Width, 0) || math.IsInf(p.Height, 0) {
			return nil, fmt.Errorf("svgout: page of %vx%v points is out of range", p.Width, p.Height)
		}
		out = append(out, r.page(p))
	}
	return out, nil
}

type glyphKey struct {
	face *text.Face
	gid  uint16
}

type renderer struct {
	fonts         *text.FontSet
	rootDir       string
	allowExternal bool
	opts          Options
	glyphs        map[glyphKey][]text.Segment
	// images caches the encoded data URI of each loaded image, "" for one
	// that could not be used.
	images map[string]string
	// totalPixels accumulates the decoded pixels of the images encoded so
	// far, bounded by maxTotalImagePixels (the same budget as raster).
	totalPixels int

	// Per-page state.
	buf    bytes.Buffer
	nextID int
	open   int // clip groups currently open
}

// num formats a coordinate: finite, at most 3 decimals, no trailing zeros.
func num(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "0"
	}
	v = math.Round(v*1000) / 1000
	if v == 0 {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// esc escapes s for use as XML text or as a double-quoted attribute value.
// Characters XML cannot carry are dropped.
func esc(s string) string {
	var clean strings.Builder
	for _, ch := range s {
		if ch == '\t' || ch == '\n' || ch == '\r' || (ch >= 0x20 && ch != 0xFFFE && ch != 0xFFFF) {
			clean.WriteRune(ch)
		}
	}
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(clean.String()))
	return b.String()
}

func hex2(v float64) string {
	if math.IsNaN(v) {
		v = 0
	}
	return fmt.Sprintf("%02x", uint8(math.Round(min(max(v, 0), 1)*255)))
}

// paint returns the SVG attributes for painting with c: attr is "fill" or
// "stroke".
func paint(attr string, c css.Color) string {
	return paintAs(attr, attr+"-opacity", c)
}

// paintAs is paint with explicit color and opacity attribute names, such as
// stop-color and stop-opacity.
func paintAs(colorAttr, opacityAttr string, c css.Color) string {
	s := fmt.Sprintf(` %s="#%s%s%s"`, colorAttr, hex2(c.R), hex2(c.G), hex2(c.B))
	if a := c.Alpha(); a < 1 {
		s += fmt.Sprintf(` %s="%s"`, opacityAttr, num(a))
	}
	return s
}

func (r *renderer) printf(format string, args ...any) { fmt.Fprintf(&r.buf, format, args...) }

func (r *renderer) id(prefix string) string {
	r.nextID++
	return prefix + strconv.Itoa(r.nextID)
}

func (r *renderer) page(p *layout.Page) []byte {
	r.buf.Reset()
	r.nextID = 0
	r.open = 0
	w, h := num(p.Width), num(p.Height)
	r.printf(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="%s" height="%s" viewBox="0 0 %s %s">`+"\n", w, h, w, h)
	r.printf(`<rect width="%s" height="%s" fill="#ffffff"/>`+"\n", w, h)
	scaled := p.Scale > 0 && p.Scale != 1
	if scaled {
		r.printf(`<g transform="scale(%s)">`+"\n", num(p.Scale))
	}
	for i, it := range p.Items {
		r.item(i, it)
	}
	for r.open > 0 {
		r.buf.WriteString("</g>\n")
		r.open--
	}
	if scaled {
		r.buf.WriteString("</g>\n")
	}
	r.buf.WriteString("</svg>\n")
	return append([]byte(nil), r.buf.Bytes()...)
}

// itemInfo is what Debug records about one item.
type itemInfo struct {
	typ, text string
	control   string
	source    layout.ItemSource
}

func (r *renderer) item(i int, it layout.Item) {
	var info itemInfo
	switch it := it.(type) {
	case layout.TextItem:
		info = itemInfo{typ: "text", text: it.Text, source: it.Source}
		if it.Control != nil {
			info.control = it.Control.Tag + "#" + it.Control.Attr["id"]
		}
	case layout.RectItem:
		info = itemInfo{typ: "rect", source: it.Source}
		if it.Control != nil {
			info.control = it.Control.Tag + "#" + it.Control.Attr["id"]
		}
	case layout.LineItem:
		info = itemInfo{typ: "line"}
	case layout.ImageItem:
		info = itemInfo{typ: "image", source: it.Source}
	case layout.BackgroundImageItem:
		info = itemInfo{typ: "background"}
	case layout.GradientItem:
		info = itemInfo{typ: "gradient"}
	case layout.ClipItem:
		info = itemInfo{typ: "clip"}
	default:
		return
	}
	attrs := ""
	if r.opts.Debug {
		attrs = fmt.Sprintf(` data-item-index="%d" data-item-type="%s"`, i, info.typ)
		if info.text != "" {
			attrs += ` data-text="` + esc(info.text) + `"`
		}
		if info.control != "" {
			attrs += ` data-control="` + esc(info.control) + `"`
		}
		if s := info.source; s.Tag != "" {
			if s.Line > 0 {
				attrs += fmt.Sprintf(` data-src-line="%d"`, s.Line)
			}
			attrs += ` data-node-path="` + esc(s.Path) + `"`
		}
	}
	// A clip start opens a group that outlives this item, so it carries the
	// Debug attributes itself instead of being wrapped.
	if c, ok := it.(layout.ClipItem); ok {
		r.clip(c, attrs)
		return
	}
	if r.opts.Debug {
		r.printf("<g%s>\n", attrs)
	}
	switch it := it.(type) {
	case layout.TextItem:
		r.text(it)
	case layout.RectItem:
		r.rect(it)
	case layout.LineItem:
		r.line(it)
	case layout.ImageItem:
		r.image(it)
	case layout.BackgroundImageItem:
		r.background(it)
	case layout.GradientItem:
		r.gradient(it)
	}
	if r.opts.Debug {
		r.buf.WriteString("</g>\n")
	}
}

func (r *renderer) clip(it layout.ClipItem, attrs string) {
	if it.End {
		if r.open > 0 {
			r.buf.WriteString("</g>\n")
			r.open--
		}
		return
	}
	if a, ok := it.Group(); ok {
		// An opacity group (Issue #695) needs no clip: a <g opacity>
		// composites its content once.
		r.printf(`<g opacity="%s"%s>`+"\n", num(a), attrs)
		r.open++
		return
	}
	id := r.id("clip")
	r.printf(`<clipPath id="%s"><rect x="%s" y="%s" width="%s" height="%s"/></clipPath>`+"\n", id, num(it.X), num(it.Y), num(max(it.W, 0)), num(max(it.H, 0)))
	r.printf(`<g clip-path="url(#%s)"%s>`+"\n", id, attrs)
	r.open++
}

func (r *renderer) face(it layout.TextItem) *text.Face {
	if it.Face != nil {
		return it.Face
	}
	if r.fonts != nil {
		return r.fonts.BaseFace(it.Bold, it.Italic)
	}
	return nil
}

func (r *renderer) text(it layout.TextItem) {
	face := r.face(it)
	if face == nil || !(it.Size > 0) {
		return
	}
	if r.opts.TextMode == TextModeOutline {
		r.textOutline(it, face)
		return
	}
	family := "sans-serif"
	if n := face.FamilyName(); n != "" {
		family = "'" + esc(strings.ReplaceAll(n, "'", "")) + "', sans-serif"
	}
	s := fmt.Sprintf(`<text x="%s" y="%s" font-family="%s" font-size="%s"`, num(it.X), num(it.Y), family, num(it.Size))
	if it.Bold {
		s += ` font-weight="bold"`
	}
	if it.Italic {
		s += ` font-style="italic"`
	}
	if width := face.Measure(it.Text, it.Size); width > 0 {
		// Pin the run to the width layout measured, so a viewer with a
		// different font still ends the run where layout expects.
		s += fmt.Sprintf(` textLength="%s" lengthAdjust="spacing"`, num(width))
	}
	switch {
	case it.Underline && it.LineThrough:
		s += ` text-decoration="underline line-through"`
	case it.Underline:
		s += ` text-decoration="underline"`
	case it.LineThrough:
		s += ` text-decoration="line-through"`
	}
	s += paint("fill", it.Color)
	r.printf(`%s xml:space="preserve">%s</text>`+"\n", s, esc(it.Text))
}

// textOutline draws the glyphs as one path, the way the viewer's backend does.
func (r *renderer) textOutline(it layout.TextItem, face *text.Face) {
	gs := it.Size / face.UnitsPerEm()
	penX := it.X
	var d strings.Builder
	open := false
	pt := func(bx float64, p text.Point) string {
		return num(bx+p.X*gs) + " " + num(it.Y-p.Y*gs)
	}
	for _, ch := range it.Text {
		if ch < 0x20 || text.IsEmojiJoiner(ch) {
			continue
		}
		gid := face.GlyphID(ch)
		key := glyphKey{face, gid}
		segs, ok := r.glyphs[key]
		if !ok {
			segs = face.GlyphOutline(gid)
			r.glyphs[key] = segs
		}
		for _, s := range segs {
			switch s.Type {
			case text.SegMoveTo:
				if open {
					d.WriteString("Z")
				}
				d.WriteString("M" + pt(penX, s.Points[0]))
				open = true
			case text.SegLineTo:
				if open {
					d.WriteString("L" + pt(penX, s.Points[0]))
				}
			case text.SegQuadTo:
				if open {
					d.WriteString("Q" + pt(penX, s.Points[0]) + " " + pt(penX, s.Points[1]))
				}
			case text.SegCubeTo:
				if open {
					d.WriteString("C" + pt(penX, s.Points[0]) + " " + pt(penX, s.Points[1]) + " " + pt(penX, s.Points[2]))
				}
			}
		}
		penX += face.Advance(ch, it.Size)
	}
	if open {
		d.WriteString("Z")
	}
	if d.Len() > 0 {
		r.printf(`<path d="%s"%s/>`+"\n", d.String(), paint("fill", it.Color))
	}
	if it.Underline {
		th := max(it.Size/18, 0.5)
		r.printf(`<rect x="%s" y="%s" width="%s" height="%s"%s/>`+"\n", num(it.X), num(it.Y+it.Size*0.12), num(penX-it.X), num(th), paint("fill", it.Color))
	}
	if it.LineThrough {
		th := max(it.Size/18, 0.5)
		r.printf(`<rect x="%s" y="%s" width="%s" height="%s"%s/>`+"\n", num(it.X), num(it.Y-it.Size*0.35), num(penX-it.X), num(th), paint("fill", it.Color))
	}
}

// roundedD returns the path data of a rectangle with elliptical corners.
// rx and ry are ordered top-left, top-right, bottom-right, bottom-left, as in
// layout.RectItem.
func roundedD(x, y, w, h float64, rx, ry [4]float64) string {
	var cx, cy [4]float64
	for i := range rx {
		cx[i] = min(max(rx[i], 0), w/2)
		cy[i] = min(max(ry[i], 0), h/2)
		if !(cx[i] > 0 && cy[i] > 0) {
			cx[i], cy[i] = 0, 0
		}
	}
	var d strings.Builder
	p := func(px, py float64) string { return num(px) + " " + num(py) }
	d.WriteString("M" + p(x+cx[0], y))
	d.WriteString("L" + p(x+w-cx[1], y))
	if cx[1] > 0 {
		d.WriteString("C" + p(x+w-cx[1]+kappa*cx[1], y) + " " + p(x+w, y+cy[1]-kappa*cy[1]) + " " + p(x+w, y+cy[1]))
	}
	d.WriteString("L" + p(x+w, y+h-cy[2]))
	if cx[2] > 0 {
		d.WriteString("C" + p(x+w, y+h-cy[2]+kappa*cy[2]) + " " + p(x+w-cx[2]+kappa*cx[2], y+h) + " " + p(x+w-cx[2], y+h))
	}
	d.WriteString("L" + p(x+cx[3], y+h))
	if cx[3] > 0 {
		d.WriteString("C" + p(x+cx[3]-kappa*cx[3], y+h) + " " + p(x, y+h-cy[3]+kappa*cy[3]) + " " + p(x, y+h-cy[3]))
	}
	d.WriteString("L" + p(x, y+cy[0]))
	if cx[0] > 0 {
		d.WriteString("C" + p(x, y+cy[0]-kappa*cy[0]) + " " + p(x+cx[0]-kappa*cx[0], y) + " " + p(x+cx[0], y))
	}
	d.WriteString("Z")
	return d.String()
}

func hasRadius(rx, ry [4]float64) bool { return rx != [4]float64{} && ry != [4]float64{} }

// shape returns the element for a box: a <rect>, or a <path> when it has
// rounded corners. extra holds the paint attributes.
func shape(x, y, w, h float64, rx, ry [4]float64, extra string) string {
	if hasRadius(rx, ry) {
		return fmt.Sprintf(`<path d="%s"%s/>`, roundedD(x, y, w, h, rx, ry), extra)
	}
	return fmt.Sprintf(`<rect x="%s" y="%s" width="%s" height="%s"%s/>`, num(x), num(y), num(w), num(h), extra)
}

func (r *renderer) rect(it layout.RectItem) {
	if it.Fill == nil && it.Stroke == nil {
		return
	}
	if !(it.W >= 0) || !(it.H >= 0) {
		return
	}
	extra := ` fill="none"`
	if it.Fill != nil {
		extra = paint("fill", *it.Fill)
	}
	if it.Stroke != nil {
		lw := it.LineWidth
		if !(lw > 0) {
			lw = 1 // a hairline
		}
		extra += paint("stroke", *it.Stroke) + fmt.Sprintf(` stroke-width="%s"`, num(lw))
	}
	r.buf.WriteString(shape(it.X, it.Y, it.W, it.H, it.RadiusX, it.RadiusY, extra) + "\n")
}

// line draws a straight line with the same dash pattern as package raster:
// dashes are 3 line widths long with 2 line width gaps, dots are round and
// spaced 2 line widths apart.
func (r *renderer) line(it layout.LineItem) {
	lw := it.LineWidth
	if !(lw > 0) {
		lw = 1
	}
	extra := paint("stroke", it.Color) + fmt.Sprintf(` stroke-width="%s"`, num(lw))
	switch it.Style {
	case "dashed":
		extra += fmt.Sprintf(` stroke-dasharray="%s %s"`, num(3*lw), num(2*lw))
	case "dotted":
		extra += fmt.Sprintf(` stroke-linecap="round" stroke-dasharray="0 %s"`, num(2*lw))
	}
	r.printf(`<line x1="%s" y1="%s" x2="%s" y2="%s"%s/>`+"\n", num(it.X1), num(it.Y1), num(it.X2), num(it.Y2), extra)
}

func (r *renderer) image(it layout.ImageItem) {
	if !(it.W > 0) || !(it.H > 0) {
		return
	}
	uri := r.imageURI(it.Src, it.Dir, it.W, it.H)
	if uri == "" {
		return
	}
	if it.ClipW > 0 && it.ClipH > 0 {
		id := r.id("fitclip")
		r.printf(`<clipPath id="%s"><rect x="%s" y="%s" width="%s" height="%s"/></clipPath>`+"\n",
			id, num(it.ClipX), num(it.ClipY), num(it.ClipW), num(it.ClipH))
		r.printf(`<g clip-path="url(#%s)">`+"\n", id)
		defer r.printf("</g>\n")
	}
	r.printf(`<image x="%s" y="%s" width="%s" height="%s" preserveAspectRatio="none"%s xlink:href="%s"/>`+"\n", num(it.X), num(it.Y), num(it.W), num(it.H), opacityAttr(it.Alpha()), uri)
}

// opacityAttr returns an opacity attribute for a, or "" when a is 1 so an
// opaque image's output stays as it was.
func opacityAttr(a float64) string {
	if a >= 1 {
		return ""
	}
	return fmt.Sprintf(` opacity="%s"`, num(a))
}

func (r *renderer) background(it layout.BackgroundImageItem) {
	if !(it.W > 0) || !(it.H > 0) || !(it.TileW > 0) || !(it.TileH > 0) {
		return
	}
	uri := r.imageURI(it.Src, it.Dir, it.TileW, it.TileH)
	if uri == "" {
		return
	}
	clipID, patID := r.id("bgclip"), r.id("bgpat")
	r.printf(`<clipPath id="%s">%s</clipPath>`+"\n", clipID, shape(it.X, it.Y, it.W, it.H, it.RadiusX, it.RadiusY, ""))
	r.printf(`<pattern id="%s" patternUnits="userSpaceOnUse" x="%s" y="%s" width="%s" height="%s"><image width="%s" height="%s" preserveAspectRatio="none" xlink:href="%s"/></pattern>`+"\n",
		patID, num(it.OriginX), num(it.OriginY), num(it.TileW), num(it.TileH), num(it.TileW), num(it.TileH), uri)
	// A pattern repeats forever; an axis that does not repeat is limited to
	// the one tile.
	x, w := it.X, it.W
	if !it.RepeatX {
		x, w = it.OriginX, it.TileW
	}
	y, h := it.Y, it.H
	if !it.RepeatY {
		y, h = it.OriginY, it.TileH
	}
	r.printf(`<g clip-path="url(#%s)"><rect x="%s" y="%s" width="%s" height="%s" fill="url(#%s)"%s/></g>`+"\n", clipID, num(x), num(y), num(w), num(h), patID, opacityAttr(it.Alpha()))
}

// gradient draws a linear gradient over the border box. Stop positions
// outside 0..1 are clamped, which only differs from CSS for stops that lie
// beyond the gradient line.
func (r *renderer) gradient(it layout.GradientItem) {
	if !(it.W > 0) || !(it.H > 0) || !(it.LineLen > 0) || len(it.Stops) == 0 {
		return
	}
	cx, cy := it.GradX+it.GradW/2, it.GradY+it.GradH/2
	hx, hy := it.VX*it.LineLen/2, it.VY*it.LineLen/2
	gid, cid := r.id("grad"), r.id("gradclip")
	r.printf(`<linearGradient id="%s" gradientUnits="userSpaceOnUse" x1="%s" y1="%s" x2="%s" y2="%s">`, gid, num(cx-hx), num(cy-hy), num(cx+hx), num(cy+hy))
	for _, s := range it.Stops {
		r.printf(`<stop offset="%s"%s/>`, num(min(max(s.Pos, 0), 1)), paintAs("stop-color", "stop-opacity", s.Color))
	}
	r.buf.WriteString("</linearGradient>\n")
	r.printf(`<clipPath id="%s">%s</clipPath>`+"\n", cid, shape(it.X, it.Y, it.W, it.H, it.RadiusX, it.RadiusY, ""))
	r.printf(`<g clip-path="url(#%s)"><rect x="%s" y="%s" width="%s" height="%s" fill="url(#%s)"/></g>`+"\n", cid, num(it.X), num(it.Y), num(it.W), num(it.H), gid)
}

// imageURI returns the data URI for the image at src (a file resolved against
// dir, or a data: URI), or "" if it cannot be used. An input SVG image is
// rasterized to PNG at about twice its display size (dispW x dispH points).
func (r *renderer) imageURI(src, dir string, dispW, dispH float64) string {
	key := src
	if len(src) < 5 || !strings.EqualFold(src[:5], "data:") {
		key = dir + "\x00" + src
	}
	key += fmt.Sprintf("\x00%d\x00%d", int(math.Ceil(dispW)), int(math.Ceil(dispH)))
	if uri, ok := r.images[key]; ok {
		return uri
	}
	uri := r.encodeImage(src, dir, dispW, dispH)
	r.images[key] = uri
	return uri
}

func (r *renderer) encodeImage(src, dir string, dispW, dispH float64) string {
	data, isData, err := datauri.Decode(src)
	if !isData {
		p := src
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		data, err = filex.ReadUnder(r.rootDir, p, maxImageFileSize, r.allowExternal)
	}
	if err != nil || len(data) == 0 {
		return ""
	}
	cw, ch, err := svgimg.ConfigOfErr(data)
	if err != nil || cw < 1 || ch < 1 || cw > maxImageDim || ch > maxImageDim || cw*ch > maxImagePixels {
		return ""
	}
	if svgimg.IsSVG(data) {
		w := min(max(int(math.Ceil(dispW*2)), cw), maxSVGRasterSide)
		h := min(max(int(math.Ceil(dispH*2)), ch), maxSVGRasterSide)
		if !r.addPixels(w * h) {
			return ""
		}
		img, err := svgimg.Rasterize(data, w, h)
		if err != nil {
			return ""
		}
		return pngURI(img)
	}
	// PNG, JPEG and GIF go in as they are; anything else the decoder knows
	// is converted to PNG.
	if cfg, format, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		if !r.addPixels(cfg.Width * cfg.Height) {
			return ""
		}
		switch format {
		case "png", "jpeg", "gif":
			return "data:image/" + format + ";base64," + base64.StdEncoding.EncodeToString(data)
		}
	}
	img, err := svgimg.DecodeOf(data)
	if err != nil {
		return ""
	}
	return pngURI(img)
}

// addPixels charges n decoded pixels against the total image budget and
// reports whether they still fit.
func (r *renderer) addPixels(n int) bool {
	if r.totalPixels+n > maxTotalImagePixels {
		return false
	}
	r.totalPixels += n
	return true
}

func pngURI(img image.Image) string {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}
