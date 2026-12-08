package svgimg

// oksvg draws neither <text> (it has no font loader that accepts TTF/OTF)
// nor <image>. Rasterize therefore walks the SVG a second time, collects
// those two element kinds in document order, and paints them over the
// rasterizer's output (see drawOverlay).
//
// Supported subset:
//   - <text> with x / y (first value of a list), font-family, font-size,
//     font-weight, font-style, fill, fill-opacity, text-anchor,
//     text-decoration=underline, textLength with lengthAdjust=spacing and
//     xml:space; the attributes may sit on the element, on an ancestor
//     (svg / g / text) or in a style="" declaration list.
//   - <tspan>: its text is drawn with the tspan's own style. A tspan with
//     x / y starts a new run at that position; one without continues after
//     the previous run. dx / dy and per-character x lists are ignored, and
//     textLength applies to the whole <text> only.
//   - <image> whose href / xlink:href is a data: URI (PNG, JPEG, GIF or a
//     nested SVG), honouring preserveAspectRatio="none" and the default
//     meet (centred, aspect ratio kept). External references are not
//     loaded: Rasterize has no base directory. An <image> without both
//     width and height is skipped.
//   - Elements that are not rendered directly (defs, clipPath, mask,
//     pattern, symbol, marker, ...) are skipped with their subtree, and so
//     is any element carrying a transform attribute (and its subtree):
//     transforms are not applied, and a wrong position is worse than none.
//   - Whitespace is collapsed per run unless xml:space="preserve"; the
//     first and last run of a <text> are trimmed.
//
// Missing fonts (LoadFontSet failing) disable text but not images or shapes.
//
// Known limits of the overlay approach: text and images are painted after
// all oksvg shapes, so a shape that follows them in document order does not
// cover them. Coordinates follow oksvg's SetTarget mapping (independent
// x/y scales, the root preserveAspectRatio is not applied), and glyphs are
// not stretched when the x and y scales differ.

import (
	"bytes"
	"encoding/xml"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"sync"

	// Decoders for the formats an embedded <image> may use.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/datauri"
	"github.com/kujirahand/asagao-browser/internal/fontcfg"
	"github.com/kujirahand/asagao-browser/internal/text"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

const (
	maxOverlayItems = 20000 // text + image elements painted per SVG
	maxOverlayDepth = 2     // nested SVG <image> levels
	maxOverlayCoord = 1e7   // user-unit magnitude considered sane
)

var (
	overlayFontsMu sync.Mutex
	overlayFonts   *text.FontSet
)

// defaultOverlayFonts loads the system font set on first use and caches it.
// A failed load returns nil (text is then skipped) and is retried next time.
func defaultOverlayFonts() *text.FontSet {
	overlayFontsMu.Lock()
	defer overlayFontsMu.Unlock()
	if overlayFonts != nil {
		return overlayFonts
	}
	fs, err := text.LoadFontSet(fontcfg.Paths(fontcfg.Gather("")), "", "", "", "")
	if err != nil {
		return nil
	}
	overlayFonts = fs
	return fs
}

// textStyle is the inherited presentation state relevant to text.
type textStyle struct {
	fill        string // "" = black, "none" = not painted
	fillOpacity float64
	families    []string
	size        float64 // user units
	bold        bool
	italic      bool
	anchor      string
	preserve    bool
}

func defaultTextStyle() textStyle {
	return textStyle{fillOpacity: 1, size: 16}
}

// apply overlays the presentation attributes (and style="" declarations)
// of one element onto s.
func (s textStyle) apply(attrs map[string]string) textStyle {
	get := func(name string) (string, bool) {
		// Within style="", the last declaration of a property wins (CSS
		// cascade); a style declaration wins over the presentation
		// attribute of the same name.
		found := ""
		for _, decl := range strings.Split(attrs["style"], ";") {
			if k, v, ok := strings.Cut(decl, ":"); ok && strings.TrimSpace(k) == name {
				found = strings.TrimSpace(v)
			}
		}
		if found != "" {
			return found, true
		}
		v, ok := attrs[name]
		return strings.TrimSpace(v), ok
	}
	if v, ok := get("fill"); ok && v != "" {
		// An unparseable fill is an invalid declaration: ignore it and
		// keep the inherited value instead of falling back to black.
		switch strings.ToLower(v) {
		case "none", "transparent", "currentcolor":
			s.fill = v
		default:
			if _, ok := css.ParseColor(v); ok {
				s.fill = v
			}
		}
	}
	if v, ok := get("fill-opacity"); ok {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 0 && f <= 1 {
			s.fillOpacity = f
		}
	}
	if v, ok := get("font-family"); ok && v != "" {
		s.families = splitFamilies(v)
	}
	if v, ok := get("font-size"); ok {
		if f, ok := length(v, 0); ok && f > 0 {
			s.size = f
		}
	}
	if v, ok := get("font-weight"); ok {
		switch w := strings.ToLower(v); w {
		case "bold", "bolder":
			s.bold = true
		case "normal", "lighter":
			s.bold = false
		default:
			if n, err := strconv.Atoi(w); err == nil {
				s.bold = n >= 700
			}
		}
	}
	if v, ok := get("font-style"); ok {
		s.italic = v == "italic" || v == "oblique"
	}
	if v, ok := get("text-anchor"); ok {
		s.anchor = v
	}
	if v, ok := attrs["xml:space"]; ok {
		s.preserve = v == "preserve"
	}
	return s
}

func splitFamilies(v string) []string {
	var out []string
	for _, f := range strings.Split(v, ",") {
		f = strings.Trim(strings.TrimSpace(f), `"'`)
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

// textRun is a stretch of text drawn with one style.
type textRun struct {
	s          string
	style      textStyle
	hasX, hasY bool
	x, y       float64
}

// overlayItem is one <text> or <image>, in document order.
type overlayItem struct {
	// text
	runs       []textRun
	textLength float64
	spacing    bool // lengthAdjust="spacing"
	underline  bool

	// image
	isImage bool
	href    string
	x, y    float64
	w, h    float64
	stretch bool // preserveAspectRatio="none"
}

// unrendered lists elements whose subtree is not painted in place.
var unrendered = map[string]bool{
	"defs": true, "clipPath": true, "mask": true, "pattern": true,
	"symbol": true, "marker": true, "style": true, "script": true,
	"title": true, "desc": true, "metadata": true, "linearGradient": true,
	"radialGradient": true, "filter": true, "foreignObject": true,
}

// overlayView is the user-unit to pixel mapping used by oksvg's SetTarget.
type overlayView struct {
	minX, minY     float64
	scaleX, scaleY float64
}

func (v overlayView) px(x float64) float64 { return (x - v.minX) * v.scaleX }
func (v overlayView) py(y float64) float64 { return (y - v.minY) * v.scaleY }

func parseFloat(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	f, err := strconv.ParseFloat(strings.TrimSuffix(s, "px"), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || math.Abs(f) > maxOverlayCoord {
		return 0, false
	}
	return f, true
}

// firstNumber reads the first value of an x / y list.
func firstNumber(s string) (float64, bool) {
	f := strings.Fields(strings.ReplaceAll(s, ",", " "))
	if len(f) == 0 {
		return 0, false
	}
	return parseFloat(f[0])
}

func attrMap(el xml.StartElement) map[string]string {
	m := make(map[string]string, len(el.Attr))
	for _, a := range el.Attr {
		name := a.Name.Local
		switch {
		case a.Name.Space == "xlink" || a.Name.Space == "http://www.w3.org/1999/xlink":
			name = "xlink:" + name
		case a.Name.Space == "xml" || a.Name.Space == "http://www.w3.org/XML/1998/namespace":
			name = "xml:" + name
		}
		m[name] = a.Value
	}
	return m
}

// collectOverlay parses data and returns the view mapping plus the text and
// image items in document order. A malformed document yields whatever was
// read before the error.
func collectOverlay(data []byte, w, h int) (overlayView, []overlayItem) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	d.Entity = xml.HTMLEntity

	view := overlayView{scaleX: 1, scaleY: 1}
	var items []overlayItem
	styles := []textStyle{defaultTextStyle()}
	skip := 0 // depth inside a skipped subtree
	var cur *overlayItem
	var run *textRun
	var pending struct {
		hasX, hasY bool
		x, y       float64
	}
	gotRoot := false

	for {
		tok, err := d.Token()
		if err != nil || len(items) >= maxOverlayItems {
			break // EOF, or a malformed tail: keep what was read
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if skip > 0 {
				skip++
				continue
			}
			name := t.Name.Local
			attrs := attrMap(t)
			if !gotRoot {
				gotRoot = true
				view = rootView(attrs, data, w, h)
			} else if unrendered[name] {
				skip = 1
				continue
			}
			if _, has := attrs["transform"]; has && gotRoot && name != "svg" {
				skip = 1
				continue
			}
			style := styles[len(styles)-1].apply(attrs)
			styles = append(styles, style)
			switch name {
			case "text":
				cur = &overlayItem{underline: strings.Contains(attrs["text-decoration"], "underline")}
				cur.textLength, _ = parseFloat(attrs["textLength"])
				cur.spacing = attrs["lengthAdjust"] != "spacingAndGlyphs"
				pending.x, pending.hasX = firstNumber(attrs["x"])
				pending.y, pending.hasY = firstNumber(attrs["y"])
				if !pending.hasX {
					pending.x, pending.hasX = 0, true
				}
				if !pending.hasY {
					pending.y, pending.hasY = 0, true
				}
				run = nil
			case "tspan":
				if cur != nil {
					run = nil
					if x, ok := firstNumber(attrs["x"]); ok {
						pending.x, pending.hasX = x, true
					}
					if y, ok := firstNumber(attrs["y"]); ok {
						pending.y, pending.hasY = y, true
					}
					if strings.Contains(attrs["text-decoration"], "underline") {
						cur.underline = true
					}
				}
			case "image":
				if cur != nil {
					break
				}
				it := overlayItem{isImage: true}
				it.href = attrs["href"]
				if it.href == "" {
					it.href = attrs["xlink:href"]
				}
				it.x, _ = parseFloat(attrs["x"])
				it.y, _ = parseFloat(attrs["y"])
				var okW, okH bool
				it.w, okW = parseFloat(attrs["width"])
				it.h, okH = parseFloat(attrs["height"])
				it.stretch = strings.HasPrefix(strings.TrimSpace(attrs["preserveAspectRatio"]), "none")
				if okW && okH && it.w > 0 && it.h > 0 {
					items = append(items, it)
				}
			}
		case xml.CharData:
			if skip > 0 || cur == nil {
				continue
			}
			if run == nil {
				cur.runs = append(cur.runs, textRun{style: styles[len(styles)-1],
					hasX: pending.hasX, hasY: pending.hasY, x: pending.x, y: pending.y})
				run = &cur.runs[len(cur.runs)-1]
				pending.hasX, pending.hasY = false, false
			}
			run.s += string(t)
		case xml.EndElement:
			if skip > 0 {
				skip--
				continue
			}
			if len(styles) > 1 {
				styles = styles[:len(styles)-1]
			}
			switch t.Name.Local {
			case "text":
				if cur != nil {
					items = append(items, *cur)
				}
				cur, run = nil, nil
			case "tspan":
				run = nil
			}
		}
	}
	return view, items
}

// rootView derives the user-unit mapping the way oksvg's SetTarget does:
// the viewBox (or, without one, the width/height) is stretched to fill the
// w x h target independently on each axis.
func rootView(attrs map[string]string, data []byte, w, h int) overlayView {
	var minX, minY, vbW, vbH float64
	if vb, ok := attrs["viewBox"]; ok {
		parts := strings.Fields(strings.ReplaceAll(vb, ",", " "))
		if len(parts) == 4 {
			var n [4]float64
			good := true
			for i, p := range parts {
				f, err := strconv.ParseFloat(p, 64)
				if err != nil {
					good = false
					break
				}
				n[i] = f
			}
			if good && n[2] > 0 && n[3] > 0 {
				minX, minY, vbW, vbH = n[0], n[1], n[2], n[3]
			}
		}
	}
	if vbW <= 0 {
		aw, okW := length(attrs["width"], 0)
		ah, okH := length(attrs["height"], 0)
		if okW && okH && aw > 0 && ah > 0 {
			vbW, vbH = aw, ah
		} else if cw, ch, ok := Config(data); ok {
			vbW, vbH = float64(cw), float64(ch)
		} else {
			vbW, vbH = float64(w), float64(h)
		}
	}
	return overlayView{minX: minX, minY: minY, scaleX: float64(w) / vbW, scaleY: float64(h) / vbH}
}

// drawOverlay paints the text and image elements of data over img. A panic
// while doing so is swallowed so the already drawn shapes are kept.
func drawOverlay(img *image.RGBA, data []byte, depth int) {
	defer func() { _ = recover() }()
	b := img.Bounds()
	view, items := collectOverlay(data, b.Dx(), b.Dy())
	if len(items) == 0 {
		return
	}
	var fonts *text.FontSet
	faces := map[faceKey]font.Face{}
	for _, it := range items {
		if it.isImage {
			drawOverlayImage(img, view, it, depth)
			continue
		}
		if fonts == nil {
			if fonts = defaultOverlayFonts(); fonts == nil {
				continue
			}
		}
		drawOverlayText(img, view, it, fonts, faces)
	}
}

type faceKey struct {
	face *text.Face
	size float64
}

// collapse applies SVG's default whitespace handling to one run.
func collapse(s string, preserve bool) string {
	if preserve {
		return strings.Map(func(r rune) rune {
			if r == '\n' || r == '\r' || r == '\t' {
				return ' '
			}
			return r
		}, s)
	}
	var sb strings.Builder
	space := false
	for _, r := range s {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			space = true
			continue
		}
		if space && sb.Len() > 0 {
			sb.WriteByte(' ')
		}
		space = false
		sb.WriteRune(r)
	}
	if space && sb.Len() > 0 {
		sb.WriteByte(' ')
	}
	return sb.String()
}

func fillColor(s textStyle) (color.NRGBA, bool) {
	c := color.NRGBA{A: 255}
	switch f := strings.TrimSpace(s.fill); f {
	case "", "currentColor", "currentcolor":
	case "none", "transparent":
		return c, false
	default:
		pc, ok := css.ParseColor(f)
		if !ok || pc.IsCurrentColor() {
			break
		}
		u := func(v float64) uint8 { return uint8(math.Round(min(max(v, 0), 1) * 255)) }
		c = color.NRGBA{R: u(pc.R), G: u(pc.G), B: u(pc.B), A: u(pc.Alpha())}
	}
	c.A = uint8(math.Round(float64(c.A) * s.fillOpacity))
	return c, c.A > 0
}

func drawOverlayText(img *image.RGBA, view overlayView, it overlayItem, fonts *text.FontSet, faces map[faceKey]font.Face) {
	// Collapse whitespace and trim the element's outer edges.
	runs := make([]textRun, 0, len(it.runs))
	for _, r := range it.runs {
		r.s = collapse(r.s, r.style.preserve)
		if r.s != "" {
			runs = append(runs, r)
		}
	}
	if len(runs) == 0 {
		return
	}
	if !runs[0].style.preserve {
		runs[0].s = strings.TrimLeft(runs[0].s, " ")
	}
	last := &runs[len(runs)-1]
	if !last.style.preserve {
		last.s = strings.TrimRight(last.s, " ")
	}

	// Letter-spacing needed to reach textLength (user units per gap).
	extra := 0.0
	if it.textLength > 0 && it.spacing {
		var natural float64
		var n int
		for _, r := range runs {
			face := fonts.FaceFor(r.style.families, r.style.bold, r.style.italic)
			if face == nil {
				return
			}
			for _, ch := range r.s {
				natural += glyphAdvance(fonts, face, ch, r.style)
				n++
			}
		}
		if n > 1 {
			extra = (it.textLength - natural) / float64(n-1)
		}
	}

	penX, penY := 0.0, 0.0
	for i := 0; i < len(runs); i++ {
		r := runs[i]
		if r.hasX {
			penX = r.x
		}
		if r.hasY {
			penY = r.y
		}
		face := fonts.FaceFor(r.style.families, r.style.bold, r.style.italic)
		if face == nil || !(r.style.size > 0) {
			continue
		}
		col, paint := fillColor(r.style)
		fpx := r.style.size * view.scaleY
		if fpx > 4096 {
			continue
		}
		// Run width, for text-anchor and the underline.
		var width float64
		for _, ch := range r.s {
			if ch >= 0x20 {
				width += glyphAdvance(fonts, face, ch, r.style) + extra
			}
		}
		startX := penX
		if r.hasX {
			switch r.style.anchor {
			case "middle":
				startX -= width / 2
			case "end":
				startX -= width
			}
		}
		x := startX
		if paint {
			baseY := view.py(penY)
			for _, ch := range r.s {
				if ch < 0x20 {
					continue
				}
				gf := face
				if fb := fonts.FallbackFor(face, ch, r.style.bold); fb != nil {
					gf = fb
				}
				rf := overlayFace(faces, gf, fpx)
				if rf != nil && ch != ' ' {
					d := font.Drawer{Dst: img, Src: image.NewUniform(col), Face: rf}
					d.Dot = fixed.Point26_6{
						X: fixed.Int26_6(math.Round(view.px(x) * 64)),
						Y: fixed.Int26_6(math.Round(baseY * 64)),
					}
					d.DrawString(string(ch))
				}
				x += glyphAdvance(fonts, face, ch, r.style) + extra
			}
			if it.underline {
				thick := max(r.style.size/18*view.scaleY, 1)
				top := baseY + r.style.size*0.12*view.scaleY
				rect := image.Rect(int(math.Round(view.px(startX))), int(math.Round(top)),
					int(math.Round(view.px(startX+width))), int(math.Round(top+thick)))
				if rect.Dy() < 1 {
					rect.Max.Y = rect.Min.Y + 1
				}
				draw.Draw(img, rect.Intersect(img.Bounds()), image.NewUniform(col), image.Point{}, draw.Over)
			}
		}
		penX = startX + width
	}
}

// glyphAdvance is the advance of ch in user units, using the fallback face
// when face lacks the glyph.
func glyphAdvance(fonts *text.FontSet, face *text.Face, ch rune, st textStyle) float64 {
	if fb := fonts.FallbackFor(face, ch, st.bold); fb != nil {
		face = fb
	}
	return face.Advance(ch, st.size)
}

func overlayFace(cache map[faceKey]font.Face, face *text.Face, px float64) font.Face {
	key := faceKey{face, px}
	if f, ok := cache[key]; ok {
		return f
	}
	f, err := face.RasterFace(px, 1)
	if err != nil {
		f = nil
	}
	cache[key] = f
	return f
}

func drawOverlayImage(img *image.RGBA, view overlayView, it overlayItem, depth int) {
	payload, isData, err := datauri.Decode(strings.TrimSpace(it.href))
	if err != nil || !isData {
		return // external references are not loaded
	}
	x0, y0 := view.px(it.x), view.py(it.y)
	rw, rh := it.w*view.scaleX, it.h*view.scaleY
	if !(rw >= 0.5) || !(rh >= 0.5) {
		return
	}
	var src image.Image
	var iw, ih int
	if IsSVG(payload) {
		if depth >= maxOverlayDepth {
			return
		}
		cw, ch, ok := Config(payload)
		if !ok {
			return
		}
		// Rasterize at the box size so vectors stay sharp.
		pw, ph := int(math.Ceil(rw)), int(math.Ceil(rh))
		if !it.stretch {
			s := math.Min(rw/float64(cw), rh/float64(ch))
			pw, ph = max(int(math.Ceil(float64(cw)*s)), 1), max(int(math.Ceil(float64(ch)*s)), 1)
		}
		r, err := rasterize(payload, pw, ph, depth+1)
		if err != nil {
			return
		}
		src, iw, ih = r, pw, ph
	} else {
		cfg, _, err := image.DecodeConfig(bytes.NewReader(payload))
		if err != nil || checkRasterSize(cfg.Width, cfg.Height) != nil {
			return
		}
		dec, _, err := image.Decode(bytes.NewReader(payload))
		if err != nil {
			return
		}
		src, iw, ih = dec, cfg.Width, cfg.Height
	}
	dx, dy, dw, dh := x0, y0, rw, rh
	if !it.stretch {
		s := math.Min(rw/float64(iw), rh/float64(ih))
		dw, dh = float64(iw)*s, float64(ih)*s
		dx, dy = x0+(rw-dw)/2, y0+(rh-dh)/2
	}
	dst := image.Rect(int(math.Round(dx)), int(math.Round(dy)), int(math.Round(dx+dw)), int(math.Round(dy+dh)))
	if dst.Empty() || dst.Dx() > MaxDim*4 || dst.Dy() > MaxDim*4 {
		return
	}
	draw.CatmullRom.Scale(img, dst, src, src.Bounds(), draw.Over, nil)
}
