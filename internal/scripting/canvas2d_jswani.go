//go:build asagao_js

package scripting

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/fontcfg"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// This file is the bitmap side of Canvas 2D (Issue #224): state, path
// building, filling and stroking, text, image drawing and pixel access.
// canvas2d_paint_jswani.go has the painting pipeline (gradients, patterns,
// clipping, shadows, compositing). It knows nothing about jswani;
// canvas_jswani.go binds it to JavaScript.
//
// Simplifications: paths are flattened to polylines in device space as they
// are built (the current transform applies at construction time, as in the
// specification), and strokes use the transform's mean scale for the line
// width and dash lengths (a non-uniform scale does not make the line
// anisotropic).

// maxCanvasPixels bounds the bitmap of one canvas (and one ImageData). A
// canvas larger than this gets an empty bitmap: drawing does nothing.
const maxCanvasPixels = 1 << 24

// Bound dash expansion independently of bitmap size, including hit testing.
const maxCanvasDashSteps = 1 << 16

// pt is a point in device (bitmap pixel) space unless noted.
type pt struct{ x, y float64 }

// matrix is the 2D transform of the specification: x' = a*x + c*y + e and
// y' = b*x + d*y + f.
type matrix struct{ a, b, c, d, e, f float64 }

var identityMatrix = matrix{a: 1, d: 1}

func (m matrix) apply(x, y float64) pt {
	return pt{m.a*x + m.c*y + m.e, m.b*x + m.d*y + m.f}
}

// mul returns m * n: n is applied first, then m.
func (m matrix) mul(n matrix) matrix {
	return matrix{
		a: m.a*n.a + m.c*n.b,
		b: m.b*n.a + m.d*n.b,
		c: m.a*n.c + m.c*n.d,
		d: m.b*n.c + m.d*n.d,
		e: m.a*n.e + m.c*n.f + m.e,
		f: m.b*n.e + m.d*n.f + m.f,
	}
}

func (m matrix) det() float64 { return m.a*m.d - m.b*m.c }

func (m matrix) invert() (matrix, bool) {
	det := m.det()
	if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
		return matrix{}, false
	}
	inv := matrix{a: m.d / det, b: -m.b / det, c: -m.c / det, d: m.a / det}
	inv.e = -(inv.a*m.e + inv.c*m.f)
	inv.f = -(inv.b*m.e + inv.d*m.f)
	return inv, true
}

// canvasState is what save and restore keep.
type canvasState struct {
	fill, stroke          paintStyle
	lineWidth             float64
	lineCap               string
	lineJoin              string
	miterLimit            float64
	lineDash              []float64
	lineDashOffset        float64
	imageSmoothingEnabled bool
	imageSmoothingQuality string
	alpha                 float64
	font                  string // as set, whitespace-normalized
	fontSize              float64
	fontFamilies          []string
	bold, italic          bool
	textAlign             string
	textBase              string
	tf                    matrix
	// comp is globalCompositeOperation as set; a value that is not
	// implemented is drawn as source-over (see compositeFunc).
	comp        string
	shadowColor color.NRGBA
	shadowBlur  float64
	shadowX     float64
	shadowY     float64
	// clip is the clip mask (nil: no clip). It is replaced, never edited,
	// so a saved state keeps its own.
	clip *image.Alpha
}

func defaultCanvasState() canvasState {
	return canvasState{
		fill:                  paintStyle{col: color.NRGBA{A: 255}},
		stroke:                paintStyle{col: color.NRGBA{A: 255}},
		lineWidth:             1,
		lineCap:               "butt",
		lineJoin:              "miter",
		miterLimit:            10,
		imageSmoothingEnabled: true,
		imageSmoothingQuality: "low",
		alpha:                 1,
		font:                  "10px sans-serif",
		fontSize:              10,
		fontFamilies:          []string{"sans-serif"},
		textAlign:             "start",
		textBase:              "alphabetic",
		tf:                    identityMatrix,
		comp:                  "source-over",
	}
}

// subpath is one polyline of the current path, in device space.
type subpath struct {
	pts    []pt
	closed bool
}

// canvas2d is the bitmap and drawing context of one <canvas> element.
type canvas2d struct {
	node *dom.Node
	img  *image.RGBA
	// reqW and reqH are the size the element asked for when the bitmap
	// was made; a change of the width or height attribute resets it.
	reqW, reqH int
	st         canvasState
	stack      []canvasState
	pb         pathBuilder
	// fonts returns the font set for text; nil or a nil result means no
	// fonts are available and text draws nothing.
	fonts func() *text.FontSet
	// dirty is set by every change to the bitmap; publish clears it.
	dirty bool
}

func newCanvas2d(n *dom.Node) *canvas2d {
	c := &canvas2d{node: n, fonts: defaultCanvasFonts}
	c.reset()
	return c
}

// reset makes a blank bitmap of the size the element's attributes ask for
// and restores the default context state, as setting width or height does.
func (c *canvas2d) reset() {
	w, h := dom.CanvasSize(c.node)
	c.reqW, c.reqH = w, h
	if w > maxCanvasPixels || h > maxCanvasPixels || w*h > maxCanvasPixels {
		w, h = 0, 0
	}
	c.img = image.NewRGBA(image.Rect(0, 0, w, h))
	c.st = defaultCanvasState()
	c.stack = nil
	c.pb = pathBuilder{}
	c.dirty = false
	delete(c.node.Attr, dom.CanvasBitmapAttr)
}

// ensure resets the canvas when a script changed the size attributes
// (setAttribute included) since the bitmap was made.
func (c *canvas2d) ensure() {
	if w, h := dom.CanvasSize(c.node); w != c.reqW || h != c.reqH {
		c.reset()
	}
}

// dataURL encodes the bitmap as a PNG data URI. ok is false for an empty
// bitmap.
func (c *canvas2d) dataURL() (uri string, ok bool) {
	if c.img.Bounds().Empty() {
		return "", false
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, c.img); err != nil {
		return "", false
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), true
}

// publish stores a changed bitmap in the element's attribute, where layout
// picks it up (see dom.CanvasBitmapAttr). It reports whether the bitmap was
// actually rewritten.
func (c *canvas2d) publish() bool {
	if !c.dirty {
		return false
	}
	c.dirty = false
	uri, ok := c.dataURL()
	if !ok {
		delete(c.node.Attr, dom.CanvasBitmapAttr)
		return true
	}
	if c.node.Attr == nil {
		c.node.Attr = map[string]string{}
	}
	c.node.Attr[dom.CanvasBitmapAttr] = uri
	return true
}

// --- state ---

func (c *canvas2d) save() {
	c.ensure()
	c.stack = append(c.stack, c.st)
}

func (c *canvas2d) restore() {
	c.ensure()
	if n := len(c.stack); n > 0 {
		c.st = c.stack[n-1]
		c.stack = c.stack[:n-1]
	}
}

// transform multiplies the current transform by (a b c d e f).
func (c *canvas2d) transform(a, b, cc, d, e, f float64) {
	c.ensure()
	c.st.tf = c.st.tf.mul(matrix{a, b, cc, d, e, f})
}

func (c *canvas2d) setTransform(a, b, cc, d, e, f float64) {
	c.ensure()
	c.st.tf = matrix{a, b, cc, d, e, f}
}

// parseCanvasColor reads a CSS color string. currentColor is taken as
// black (the canvas element's color is not tracked).
func parseCanvasColor(s string) (color.NRGBA, bool) {
	col, ok := css.ParseColor(s)
	if !ok {
		return color.NRGBA{}, false
	}
	if col.IsCurrentColor() {
		return color.NRGBA{A: 255}, true
	}
	to8 := func(v float64) uint8 { return uint8(math.Max(0, math.Min(255, v*255+0.5))) }
	return color.NRGBA{R: to8(col.R), G: to8(col.G), B: to8(col.B), A: to8(col.Alpha())}, true
}

// canvasColorString serializes a color as browsers do: #rrggbb when opaque,
// rgba(r, g, b, a) otherwise.
func canvasColorString(c color.NRGBA) string {
	if c.A == 255 {
		const hex = "0123456789abcdef"
		return "#" + string([]byte{
			hex[c.R>>4], hex[c.R&15], hex[c.G>>4], hex[c.G&15], hex[c.B>>4], hex[c.B&15],
		})
	}
	// Alpha is kept in 8 bits; show the shortest decimal that maps back
	// to it, so rgba(0, 0, 255, 0.5) reads back as 0.5.
	f := float64(c.A) / 255
	alpha := math.Round(f*100) / 100
	if uint8(alpha*255+0.5) != c.A {
		alpha = math.Round(f*1000) / 1000
	}
	a := strconv.FormatFloat(alpha, 'f', -1, 64)
	return "rgba(" + strconv.Itoa(int(c.R)) + ", " + strconv.Itoa(int(c.G)) + ", " +
		strconv.Itoa(int(c.B)) + ", " + a + ")"
}

// --- path building ---

// pathBuilder builds a path as device-space polylines: every point goes
// through tf as it is added. The context's current path uses the current
// transform; a Path2D is replayed into a builder with the transform that is
// current when it is drawn.
type pathBuilder struct {
	tf   matrix
	subs []subpath
}

// builder returns the context's current path, set up to add points with the
// current transform.
func (c *canvas2d) builder() *pathBuilder {
	c.ensure()
	c.pb.tf = c.st.tf
	return &c.pb
}

func (c *canvas2d) beginPath() {
	c.ensure()
	c.pb.subs = nil
}

func (b *pathBuilder) cur() *subpath {
	if len(b.subs) == 0 {
		return nil
	}
	return &b.subs[len(b.subs)-1]
}

func (b *pathBuilder) moveTo(x, y float64) {
	b.subs = append(b.subs, subpath{pts: []pt{b.tf.apply(x, y)}})
}

func (b *pathBuilder) lineTo(x, y float64) {
	p := b.tf.apply(x, y)
	if s := b.cur(); s != nil {
		s.pts = append(s.pts, p)
		return
	}
	b.subs = append(b.subs, subpath{pts: []pt{p}})
}

// begin makes sure the path has a current subpath, starting one at (x, y)
// if not, and returns the current point (device space).
func (b *pathBuilder) begin(x, y float64) pt {
	if b.cur() == nil {
		b.subs = append(b.subs, subpath{pts: []pt{b.tf.apply(x, y)}})
	}
	s := b.cur()
	return s.pts[len(s.pts)-1]
}

func (b *pathBuilder) closePath() {
	s := b.cur()
	if s == nil {
		return
	}
	s.closed = true
	start := s.pts[0]
	b.subs = append(b.subs, subpath{pts: []pt{start}})
}

func (b *pathBuilder) quadraticCurveTo(cpx, cpy, x, y float64) {
	p0 := b.begin(cpx, cpy)
	p1, p2 := b.tf.apply(cpx, cpy), b.tf.apply(x, y)
	s := b.cur()
	s.pts = flattenQuad(p0, p1, p2, s.pts)
}

func (b *pathBuilder) bezierCurveTo(c1x, c1y, c2x, c2y, x, y float64) {
	p0 := b.begin(c1x, c1y)
	p1, p2, p3 := b.tf.apply(c1x, c1y), b.tf.apply(c2x, c2y), b.tf.apply(x, y)
	s := b.cur()
	s.pts = flattenCubic(p0, p1, p2, p3, s.pts)
}

func (b *pathBuilder) rect(x, y, w, h float64) {
	b.moveTo(x, y)
	b.lineTo(x+w, y)
	b.lineTo(x+w, y+h)
	b.lineTo(x, y+h)
	b.closePath()
}

// roundRect adds a rectangle with rounded corners as a closed subpath. r
// holds the corner radii (x and y) in the order upper-left, upper-right,
// lower-right, lower-left; they must not be negative. A radius that does
// not fit is scaled down, all of them by the same factor.
func (b *pathBuilder) roundRect(x, y, w, h float64, r [4]pt) {
	if w < 0 {
		x, w = x+w, -w
		r[0], r[1], r[2], r[3] = r[1], r[0], r[3], r[2]
	}
	if h < 0 {
		y, h = y+h, -h
		r[0], r[1], r[2], r[3] = r[3], r[2], r[1], r[0]
	}
	scale := 1.0
	fit := func(avail, sum float64) {
		if sum > avail && sum > 0 {
			scale = math.Min(scale, avail/sum)
		}
	}
	fit(w, r[0].x+r[1].x)
	fit(w, r[3].x+r[2].x)
	fit(h, r[0].y+r[3].y)
	fit(h, r[1].y+r[2].y)
	for i := range r {
		r[i] = pt{r[i].x * scale, r[i].y * scale}
	}
	ul, ur, lr, ll := r[0], r[1], r[2], r[3]
	b.moveTo(x+ul.x, y)
	b.lineTo(x+w-ur.x, y)
	b.ellipse(x+w-ur.x, y+ur.y, ur.x, ur.y, 0, -math.Pi/2, 0, false)
	b.lineTo(x+w, y+h-lr.y)
	b.ellipse(x+w-lr.x, y+h-lr.y, lr.x, lr.y, 0, 0, math.Pi/2, false)
	b.lineTo(x+ll.x, y+h)
	b.ellipse(x+ll.x, y+h-ll.y, ll.x, ll.y, 0, math.Pi/2, math.Pi, false)
	b.lineTo(x, y+ul.y)
	b.ellipse(x+ul.x, y+ul.y, ul.x, ul.y, 0, math.Pi, 3*math.Pi/2, false)
	b.closePath()
}

// ellipse adds an elliptical arc centered at (x, y), user space. The
// caller has rejected negative radii.
func (b *pathBuilder) ellipse(x, y, rx, ry, rot, a0, a1 float64, ccw bool) {
	const twoPi = 2 * math.Pi
	sweep := a1 - a0
	switch {
	case !ccw && sweep >= twoPi:
		sweep = twoPi
	case ccw && -sweep >= twoPi:
		sweep = -twoPi
	default:
		sweep = math.Mod(sweep, twoPi)
		if !ccw && sweep < 0 {
			sweep += twoPi
		}
		if ccw && sweep > 0 {
			sweep -= twoPi
		}
	}
	cr, sr := math.Cos(rot), math.Sin(rot)
	at := func(th float64) pt {
		ex, ey := rx*math.Cos(th), ry*math.Sin(th)
		return b.tf.apply(x+ex*cr-ey*sr, y+ex*sr+ey*cr)
	}
	start := at(a0)
	if s := b.cur(); s != nil {
		s.pts = append(s.pts, start)
	} else {
		b.subs = append(b.subs, subpath{pts: []pt{start}})
	}
	n := arcSegments(math.Abs(sweep), math.Max(rx, ry)*math.Sqrt(math.Abs(b.tf.det())))
	s := b.cur()
	for i := 1; i <= n; i++ {
		s.pts = append(s.pts, at(a0+sweep*float64(i)/float64(n)))
	}
}

// arcTo adds the arc of radius r tangent to the lines (current point to
// (x1, y1)) and ((x1, y1) to (x2, y2)). The caller has rejected r < 0.
func (b *pathBuilder) arcTo(x1, y1, x2, y2, r float64) {
	cur := b.begin(x1, y1)
	inv, ok := b.tf.invert()
	if !ok {
		b.lineTo(x1, y1)
		return
	}
	p0 := inv.apply(cur.x, cur.y)
	v0 := pt{p0.x - x1, p0.y - y1}
	v1 := pt{x2 - x1, y2 - y1}
	l0, l1 := math.Hypot(v0.x, v0.y), math.Hypot(v1.x, v1.y)
	cross := v0.x*v1.y - v0.y*v1.x
	if l0 == 0 || l1 == 0 || r == 0 || math.Abs(cross) < 1e-12*l0*l1 {
		b.lineTo(x1, y1)
		return
	}
	v0 = pt{v0.x / l0, v0.y / l0}
	v1 = pt{v1.x / l1, v1.y / l1}
	cosT := math.Max(-1, math.Min(1, v0.x*v1.x+v0.y*v1.y))
	theta := math.Acos(cosT)
	td := r / math.Tan(theta/2)
	t0 := pt{x1 + v0.x*td, y1 + v0.y*td}
	bis := pt{v0.x + v1.x, v0.y + v1.y}
	bl := math.Hypot(bis.x, bis.y)
	cd := r / math.Sin(theta/2)
	ctr := pt{x1 + bis.x/bl*cd, y1 + bis.y/bl*cd}
	t1 := pt{x1 + v1.x*td, y1 + v1.y*td}
	a0 := math.Atan2(t0.y-ctr.y, t0.x-ctr.x)
	a1 := math.Atan2(t1.y-ctr.y, t1.x-ctr.x)
	d := a1 - a0
	for d > math.Pi {
		d -= 2 * math.Pi
	}
	for d <= -math.Pi {
		d += 2 * math.Pi
	}
	b.lineTo(t0.x, t0.y)
	b.ellipse(ctr.x, ctr.y, r, r, 0, a0, a0+d, d < 0)
}

// segCount picks how many line segments flatten a curve whose control
// polygon is length pixels long.
func segCount(length float64) int {
	n := math.Ceil(length / 3)
	if !(n >= 4) {
		n = 4
	}
	return int(math.Min(n, 200))
}

// arcSegments picks how many segments approximate an arc of the given
// sweep (radians) and device radius within about 0.05 pixels.
func arcSegments(sweep, r float64) int {
	if !(r > 0.05) {
		return 4
	}
	step := 2 * math.Acos(1-0.05/r)
	n := math.Ceil(sweep / step)
	if !(n >= 4) {
		n = 4
	}
	return int(math.Min(n, 2000))
}

func dist(a, b pt) float64 { return math.Hypot(b.x-a.x, b.y-a.y) }

// flattenQuad appends the points of the quadratic curve p0 p1 p2 after p0.
func flattenQuad(p0, p1, p2 pt, out []pt) []pt {
	n := segCount(dist(p0, p1) + dist(p1, p2))
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		u := 1 - t
		out = append(out, pt{
			u*u*p0.x + 2*u*t*p1.x + t*t*p2.x,
			u*u*p0.y + 2*u*t*p1.y + t*t*p2.y,
		})
	}
	return out
}

// flattenCubic appends the points of the cubic curve p0 p1 p2 p3 after p0.
func flattenCubic(p0, p1, p2, p3 pt, out []pt) []pt {
	n := segCount(dist(p0, p1) + dist(p1, p2) + dist(p2, p3))
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		u := 1 - t
		a, b, cc, d := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
		out = append(out, pt{
			a*p0.x + b*p1.x + cc*p2.x + d*p3.x,
			a*p0.y + b*p1.y + cc*p2.y + d*p3.y,
		})
	}
	return out
}

// --- painting ---

// clampCoord keeps a coordinate finite and within the range the
// rasterizer handles.
func clampCoord(v float64) float64 {
	if v != v {
		return 0
	}
	return math.Max(-1e7, math.Min(1e7, v))
}

// rectPoly returns the transformed corners of a user-space rectangle.
func (c *canvas2d) rectPoly(x, y, w, h float64) []pt {
	m := c.st.tf
	return []pt{m.apply(x, y), m.apply(x+w, y), m.apply(x+w, y+h), m.apply(x, y+h)}
}

func (c *canvas2d) fillRect(x, y, w, h float64) {
	c.ensure()
	if w == 0 || h == 0 {
		return
	}
	c.paint(c.styleSource(c.st.fill), [][]pt{c.rectPoly(x, y, w, h)}, false)
}

func (c *canvas2d) clearRect(x, y, w, h float64) {
	c.ensure()
	if w == 0 || h == 0 {
		return
	}
	c.clearPolys([][]pt{c.rectPoly(x, y, w, h)})
}

func (c *canvas2d) strokeRect(x, y, w, h float64) {
	c.ensure()
	c.strokeSubs([]subpath{{pts: c.rectPoly(x, y, w, h), closed: true}})
}

// fillSubs fills the subpaths (device space) with the fill style.
func (c *canvas2d) fillSubs(subs []subpath, evenOdd bool) {
	c.ensure()
	polys := make([][]pt, 0, len(subs))
	for _, s := range subs {
		polys = append(polys, s.pts)
	}
	c.paint(c.styleSource(c.st.fill), polys, evenOdd)
}

// strokePolys builds the device-space polygons that make up the stroke of
// paths under the current line, dash and transform settings.
func (c *canvas2d) strokePolys(paths []subpath) [][]pt {
	c.ensure()
	scale := math.Sqrt(math.Abs(c.st.tf.det()))
	hw := c.st.lineWidth * scale / 2
	if !(hw > 0) || math.IsInf(hw, 0) {
		return nil
	}
	if len(c.st.lineDash) > 0 {
		dash := make([]float64, len(c.st.lineDash))
		var total float64
		for i, d := range c.st.lineDash {
			dash[i] = d * scale
			total += dash[i]
		}
		if total > 0 && !math.IsInf(total, 0) {
			budget := maxCanvasDashSteps
			var dashed []subpath
			off := c.st.lineDashOffset * scale
			for _, s := range paths {
				dashed = append(dashed, dashSubpath(s, dash, total, off, &budget)...)
				if budget == 0 {
					return nil
				}
			}
			paths = dashed
		}
	}
	var polys [][]pt
	for _, s := range paths {
		polys = appendStroke(polys, s, hw, c.st.lineCap, c.st.lineJoin, c.st.miterLimit)
	}
	return polys
}

// strokeSubs strokes the subpaths (device space) with the stroke style and
// the current line settings.
func (c *canvas2d) strokeSubs(paths []subpath) {
	if polys := c.strokePolys(paths); len(polys) > 0 {
		c.paint(c.styleSource(c.st.stroke), polys, false)
	}
}

// dashSubpath splits s into open (or full-loop closed) subpaths according to
// dash (device-space lengths, total > 0) and offset.
func dashSubpath(s subpath, dash []float64, total, offset float64, budget *int) []subpath {
	pts := make([]pt, 0, len(s.pts))
	for _, p := range s.pts {
		if len(pts) == 0 || p != pts[len(pts)-1] {
			pts = append(pts, p)
		}
	}
	if s.closed && len(pts) > 1 && pts[len(pts)-1] != pts[0] {
		pts = append(pts, pts[0])
	}
	if len(pts) < 2 {
		return nil
	}
	off := math.Mod(offset, total)
	if math.IsNaN(off) {
		off = 0
	}
	if off < 0 {
		off += total
	}
	idx := 0
	for range dash {
		if off <= 0 || off < dash[idx] {
			break
		}
		off -= dash[idx]
		idx = (idx + 1) % len(dash)
	}
	rem := dash[idx] - off

	var out []subpath
	var cur *subpath
	for i := 0; i < len(pts)-1; i++ {
		a, b := pts[i], pts[i+1]
		segLen := dist(a, b)
		if segLen == 0 || math.IsInf(segLen, 0) {
			continue
		}
		pos := 0.0
		for pos < segLen {
			*budget -= 1
			if *budget == 0 {
				return nil
			}
			if rem <= 0 {
				idx = (idx + 1) % len(dash)
				rem = dash[idx]
				if idx%2 == 1 && cur != nil {
					out = append(out, *cur)
					cur = nil
				}
				continue
			}
			step := math.Min(rem, segLen-pos)
			t0, t1 := pos/segLen, (pos+step)/segLen
			p0 := pt{a.x + (b.x-a.x)*t0, a.y + (b.y-a.y)*t0}
			p1 := pt{a.x + (b.x-a.x)*t1, a.y + (b.y-a.y)*t1}
			if idx%2 == 0 {
				if cur == nil {
					cur = &subpath{pts: []pt{p0, p1}}
				} else {
					cur.pts = append(cur.pts, p1)
				}
			}
			pos += step
			rem -= step
			if rem <= 1e-9 {
				rem = 0
				if idx%2 == 0 && cur != nil {
					out = append(out, *cur)
					cur = nil
				}
				idx = (idx + 1) % len(dash)
				rem = dash[idx]
			}
		}
	}
	if cur != nil {
		out = append(out, *cur)
	}
	if s.closed && len(out) > 0 {
		if len(out) == 1 && out[0].pts[0] == pts[0] && out[0].pts[len(out[0].pts)-1] == pts[0] {
			out[0].closed = true
		} else if len(out) >= 2 && out[0].pts[0] == pts[0] && out[len(out)-1].pts[len(out[len(out)-1].pts)-1] == pts[0] {
			out[len(out)-1].pts = append(out[len(out)-1].pts, out[0].pts[1:]...)
			out = out[1:]
		}
	}
	return out
}

// orient returns poly wound with positive signed area, so that overlapping
// stroke pieces add up under the nonzero rule instead of cancelling.
func orient(poly []pt) []pt {
	var area float64
	for i, p := range poly {
		q := poly[(i+1)%len(poly)]
		area += p.x*q.y - q.x*p.y
	}
	if area < 0 {
		for i, j := 0, len(poly)-1; i < j; i, j = i+1, j-1 {
			poly[i], poly[j] = poly[j], poly[i]
		}
	}
	return poly
}

func circlePoly(v pt, r float64) []pt {
	n := arcSegments(2*math.Pi, r)
	poly := make([]pt, n)
	for i := range poly {
		th := 2 * math.Pi * float64(i) / float64(n)
		poly[i] = pt{v.x + r*math.Cos(th), v.y + r*math.Sin(th)}
	}
	return orient(poly)
}

// appendStroke appends the polygons that make up the stroke of s, a
// half-width hw wide outline: one quad per segment plus join and cap shapes.
func appendStroke(out [][]pt, s subpath, hw float64, lineCap, join string, limit float64) [][]pt {
	pts := make([]pt, 0, len(s.pts))
	for _, p := range s.pts {
		if len(pts) == 0 || p != pts[len(pts)-1] {
			pts = append(pts, p)
		}
	}
	closed := s.closed
	if closed && len(pts) > 1 && pts[0] == pts[len(pts)-1] {
		pts = pts[:len(pts)-1]
	}
	n := len(pts)
	if n < 2 {
		return out
	}
	segs := n - 1
	if closed {
		segs = n
	}
	dir := func(i int) pt {
		a, b := pts[i], pts[(i+1)%n]
		l := math.Hypot(b.x-a.x, b.y-a.y)
		return pt{(b.x - a.x) / l, (b.y - a.y) / l}
	}
	for i := 0; i < segs; i++ {
		a, b := pts[i], pts[(i+1)%n]
		d := dir(i)
		nx, ny := -d.y*hw, d.x*hw
		out = append(out, orient([]pt{
			{a.x + nx, a.y + ny}, {b.x + nx, b.y + ny}, {b.x - nx, b.y - ny}, {a.x - nx, a.y - ny},
		}))
	}
	if closed {
		for i := 0; i < n; i++ {
			out = appendJoin(out, pts[i], dir((i+n-1)%n), dir(i), hw, join, limit)
		}
		return out
	}
	for i := 1; i < n-1; i++ {
		out = appendJoin(out, pts[i], dir(i-1), dir(i), hw, join, limit)
	}
	d0, d1 := dir(0), dir(n-2)
	out = appendCap(out, pts[0], pt{-d0.x, -d0.y}, hw, lineCap)
	return appendCap(out, pts[n-1], d1, hw, lineCap)
}

// appendJoin adds the shape that fills the outer gap where a segment with
// direction d0 meets one with direction d1 at v.
func appendJoin(out [][]pt, v, d0, d1 pt, hw float64, join string, limit float64) [][]pt {
	cross := d0.x*d1.y - d0.y*d1.x
	dot := d0.x*d1.x + d0.y*d1.y
	if math.Abs(cross) < 1e-9 && dot > 0 {
		return out
	}
	if join == "round" {
		return append(out, circlePoly(v, hw))
	}
	side := 1.0
	if cross > 0 {
		side = -1
	}
	n0 := pt{-d0.y * hw * side, d0.x * hw * side}
	n1 := pt{-d1.y * hw * side, d1.x * hw * side}
	a, b := pt{v.x + n0.x, v.y + n0.y}, pt{v.x + n1.x, v.y + n1.y}
	if join == "miter" {
		// The miter length over the line width is 1 / cos(turn / 2).
		cosHalf := math.Sqrt(math.Max(0, (1+dot)/2))
		if cosHalf > 0 && 1/cosHalf <= limit {
			tip := pt{v.x + (n0.x+n1.x)/(1+dot), v.y + (n0.y+n1.y)/(1+dot)}
			return append(out, orient([]pt{v, a, tip, b}))
		}
	}
	return append(out, orient([]pt{v, a, b}))
}

// appendCap adds the end cap at p; outDir points away from the line.
func appendCap(out [][]pt, p, outDir pt, hw float64, lineCap string) [][]pt {
	switch lineCap {
	case "round":
		return append(out, circlePoly(p, hw))
	case "square":
		nx, ny := -outDir.y*hw, outDir.x*hw
		ex, ey := outDir.x*hw, outDir.y*hw
		return append(out, orient([]pt{
			{p.x + nx, p.y + ny}, {p.x + nx + ex, p.y + ny + ey},
			{p.x - nx + ex, p.y - ny + ey}, {p.x - nx, p.y - ny},
		}))
	}
	return out
}

// --- text ---

var (
	canvasFontsMu sync.Mutex
	canvasFontSet *text.FontSet
)

// defaultCanvasFonts loads the font set canvas text draws with, on first
// use. A failed load is retried on the next call.
func defaultCanvasFonts() *text.FontSet {
	canvasFontsMu.Lock()
	defer canvasFontsMu.Unlock()
	if canvasFontSet != nil {
		return canvasFontSet
	}
	fs, err := text.LoadFontSet(fontcfg.Paths(fontcfg.Gather("")), "", "", "", "")
	if err != nil {
		return nil
	}
	canvasFontSet = fs
	return fs
}

// parseCanvasFont reads the subset of the CSS font shorthand canvas
// accepts here: optional style and weight words, a size in px, pt, em or
// rem (optionally followed by /line-height), then a family list.
func parseCanvasFont(s string) (size float64, families []string, bold, italic, ok bool) {
	fields := strings.Fields(s)
	for i, f := range fields {
		tok := f
		if j := strings.IndexByte(tok, '/'); j >= 0 {
			tok = tok[:j]
		}
		sz, isSize := fontSizePx(tok)
		if !isSize {
			continue
		}
		for _, name := range strings.Split(strings.Join(fields[i+1:], " "), ",") {
			name = strings.Trim(strings.TrimSpace(name), "\"'")
			if name != "" {
				families = append(families, name)
			}
		}
		if len(families) == 0 {
			return 0, nil, false, false, false
		}
		for _, w := range fields[:i] {
			switch strings.ToLower(w) {
			case "bold", "bolder":
				bold = true
			case "italic", "oblique":
				italic = true
			default:
				if n, err := strconv.Atoi(w); err == nil && n >= 600 {
					bold = true
				}
			}
		}
		return sz, families, bold, italic, true
	}
	return 0, nil, false, false, false
}

// fontSizePx converts a font-size token to pixels.
func fontSizePx(tok string) (float64, bool) {
	tok = strings.ToLower(tok)
	for _, u := range []struct {
		suffix string
		k      float64
	}{{"px", 1}, {"pt", 4.0 / 3}, {"rem", 16}, {"em", 16}} {
		if v, found := strings.CutSuffix(tok, u.suffix); found {
			n, err := strconv.ParseFloat(v, 64)
			if err != nil || !(n > 0) || math.IsInf(n, 0) {
				return 0, false
			}
			// The conversion itself can overflow (1e308pt), and an
			// infinite or absurd size is useless to the rasterizer.
			if px := n * u.k; !math.IsInf(px, 0) && !math.IsNaN(px) && px <= 100000 {
				return px, true
			}
			return 0, false
		}
	}
	return 0, false
}

// setFont applies a font shorthand; an unparsable value is ignored, as in
// browsers.
func (c *canvas2d) setFont(s string) {
	c.ensure()
	size, fams, bold, italic, ok := parseCanvasFont(s)
	if !ok {
		return
	}
	c.st.font = strings.Join(strings.Fields(s), " ")
	c.st.fontSize, c.st.fontFamilies, c.st.bold, c.st.italic = size, fams, bold, italic
}

type textGlyph struct {
	face *text.Face
	r    rune
	adv  float64
}

type textRun struct {
	glyphs   []textGlyph
	width    float64
	asc, des float64 // font ascent and descent in pixels
}

// measure resolves faces and advances for s at the current font.
func (c *canvas2d) measure(s string) textRun {
	s = strings.Map(func(r rune) rune {
		switch r {
		case '\t', '\n', '\v', '\f', '\r':
			return ' '
		}
		return r
	}, s)
	size := c.st.fontSize
	run := textRun{asc: size * 0.8, des: size * 0.2}
	var fs *text.FontSet
	if c.fonts != nil {
		fs = c.fonts()
	}
	var base *text.Face
	if fs != nil {
		base = fs.FaceFor(c.st.fontFamilies, c.st.bold, c.st.italic)
	}
	if base != nil {
		run.asc, run.des = base.Ascent(size), base.Descent(size)
	}
	for _, r := range s {
		face := base
		if fs != nil {
			if fb := fs.FallbackFor(base, r, c.st.bold); fb != nil {
				face = fb
			}
		}
		adv := size * 0.5
		if face != nil {
			adv = face.Advance(r, size)
		}
		run.glyphs = append(run.glyphs, textGlyph{face, r, adv})
		run.width += adv
	}
	return run
}

// textPaths returns the glyph outlines of s positioned for textAlign and
// textBaseline, as closed device-space subpaths. maxWidth > 0 squeezes the
// text horizontally to fit.
func (c *canvas2d) textPaths(s string, x, y, maxWidth float64) []subpath {
	run := c.measure(s)
	size := c.st.fontSize
	sx := 1.0
	if maxWidth > 0 && run.width > maxWidth {
		sx = maxWidth / run.width
	}
	w := run.width * sx
	switch c.st.textAlign {
	case "center":
		x -= w / 2
	case "right", "end":
		x -= w
	}
	switch c.st.textBase {
	case "top":
		y += run.asc
	case "hanging":
		y += run.asc * 0.8
	case "middle":
		y += (run.asc - run.des) / 2
	case "ideographic", "bottom":
		y -= run.des
	}
	var out []subpath
	m := c.st.tf
	pen := x
	for _, g := range run.glyphs {
		if g.face != nil {
			k := size / g.face.UnitsPerEm()
			at := func(p text.Point) pt { return m.apply(pen+p.X*k*sx, y-p.Y*k) }
			var sp *subpath
			closeSub := func() {
				if sp != nil {
					sp.closed = true
					out = append(out, *sp)
					sp = nil
				}
			}
			for _, seg := range g.face.Outline(g.r) {
				switch seg.Type {
				case text.SegMoveTo:
					closeSub()
					sp = &subpath{pts: []pt{at(seg.Points[0])}}
				case text.SegLineTo:
					if sp != nil {
						sp.pts = append(sp.pts, at(seg.Points[0]))
					}
				case text.SegQuadTo:
					if sp != nil {
						sp.pts = flattenQuad(sp.pts[len(sp.pts)-1], at(seg.Points[0]), at(seg.Points[1]), sp.pts)
					}
				case text.SegCubeTo:
					if sp != nil {
						sp.pts = flattenCubic(sp.pts[len(sp.pts)-1], at(seg.Points[0]), at(seg.Points[1]), at(seg.Points[2]), sp.pts)
					}
				}
			}
			closeSub()
		}
		pen += g.adv * sx
	}
	return out
}

func (c *canvas2d) fillText(s string, x, y, maxWidth float64) {
	c.ensure()
	c.fillSubs(c.textPaths(s, x, y, maxWidth), false)
}

func (c *canvas2d) strokeText(s string, x, y, maxWidth float64) {
	c.ensure()
	c.strokeSubs(c.textPaths(s, x, y, maxWidth))
}

// --- images and pixels ---

// toRGBA copies img into a new premultiplied bitmap whose origin is (0, 0).
func toRGBA(img image.Image) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	return out
}

// sampleNearest returns the nearest-neighbor premultiplied color of src at
// (x, y) in pixel coordinates.
func sampleNearest(src *image.RGBA, x, y float64) [4]float64 {
	b := src.Bounds()
	px := max(b.Min.X, min(b.Max.X-1, int(math.Floor(x))))
	py := max(b.Min.Y, min(b.Max.Y-1, int(math.Floor(y))))
	i := src.PixOffset(px, py)
	return [4]float64{float64(src.Pix[i]), float64(src.Pix[i+1]), float64(src.Pix[i+2]), float64(src.Pix[i+3])}
}

// sampleBicubic returns the Catmull-Rom bicubic interpolated premultiplied
// color of src at (x, y) in pixel coordinates.
func sampleBicubic(src *image.RGBA, x, y float64) [4]float64 {
	b := src.Bounds()
	gx, gy := x-0.5, y-0.5
	x0, y0 := int(math.Floor(gx)), int(math.Floor(gy))
	fx, fy := gx-float64(x0), gy-float64(y0)
	weight := func(t float64) [4]float64 {
		t2, t3 := t*t, t*t*t
		return [4]float64{
			0.5 * (-t + 2*t2 - t3),
			0.5 * (2 - 5*t2 + 3*t3),
			0.5 * (t + 4*t2 - 3*t3),
			0.5 * (-t2 + t3),
		}
	}
	wx, wy := weight(fx), weight(fy)
	var out [4]float64
	for j := -1; j <= 2; j++ {
		py := max(b.Min.Y, min(b.Max.Y-1, y0+j))
		wj := wy[j+1]
		for k := -1; k <= 2; k++ {
			px := max(b.Min.X, min(b.Max.X-1, x0+k))
			w := wj * wx[k+1]
			i := src.PixOffset(px, py)
			for c := 0; c < 4; c++ {
				out[c] += float64(src.Pix[i+c]) * w
			}
		}
	}
	for c := 0; c < 4; c++ {
		out[c] = math.Max(0, math.Min(255, out[c]))
	}
	return out
}

// sample returns the bilinearly interpolated premultiplied color of src at
// (x, y) in pixel coordinates (pixel centers at +0.5).
func sample(src *image.RGBA, x, y float64) [4]float64 {
	b := src.Bounds()
	gx, gy := x-0.5, y-0.5
	x0, y0 := math.Floor(gx), math.Floor(gy)
	fx, fy := gx-x0, gy-y0
	at := func(px, py int) [4]float64 {
		px = max(b.Min.X, min(b.Max.X-1, px))
		py = max(b.Min.Y, min(b.Max.Y-1, py))
		i := src.PixOffset(px, py)
		return [4]float64{float64(src.Pix[i]), float64(src.Pix[i+1]), float64(src.Pix[i+2]), float64(src.Pix[i+3])}
	}
	c00, c10 := at(int(x0), int(y0)), at(int(x0)+1, int(y0))
	c01, c11 := at(int(x0), int(y0)+1), at(int(x0)+1, int(y0)+1)
	var out [4]float64
	for i := range out {
		top := c00[i]*(1-fx) + c10[i]*fx
		bot := c01[i]*(1-fx) + c11[i]*fx
		out[i] = top*(1-fy) + bot*fy
	}
	return out
}

// drawImage draws the source rectangle (sx, sy, sw, sh) of src, in image
// pixels, into the destination rectangle (dx, dy, dw, dh) of user space,
// through the current transform and globalAlpha.
func (c *canvas2d) drawImage(src *image.RGBA, sx, sy, sw, sh, dx, dy, dw, dh float64) {
	c.ensure()
	b := c.img.Bounds()
	if b.Empty() || src.Bounds().Empty() || sw == 0 || sh == 0 || dw == 0 || dh == 0 {
		return
	}
	inv, ok := c.st.tf.invert()
	if !ok {
		return
	}
	corners := c.rectPoly(dx, dy, dw, dh)
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, p := range corners {
		x, y := clampCoord(p.x), clampCoord(p.y)
		minX, maxX = math.Min(minX, x), math.Max(maxX, x)
		minY, maxY = math.Min(minY, y), math.Max(maxY, y)
	}
	box := image.Rect(int(math.Floor(minX)), int(math.Floor(minY)), int(math.Ceil(maxX)), int(math.Ceil(maxY))).Intersect(b)
	if box.Empty() {
		return
	}
	// The layer is built from src before anything is composited, so src
	// may be the bitmap itself.
	layer := image.NewRGBA(box)
	sb := src.Bounds()
	for py := box.Min.Y; py < box.Max.Y; py++ {
		for px := box.Min.X; px < box.Max.X; px++ {
			u := inv.apply(float64(px)+0.5, float64(py)+0.5)
			fx, fy := (u.x-dx)/dw, (u.y-dy)/dh
			if !(fx >= 0 && fx < 1 && fy >= 0 && fy < 1) {
				continue
			}
			tx, ty := sx+fx*sw, sy+fy*sh
			if tx < 0 || ty < 0 || tx >= float64(sb.Dx()) || ty >= float64(sb.Dy()) {
				continue
			}
			var s [4]float64
			switch {
			case !c.st.imageSmoothingEnabled:
				s = sampleNearest(src, tx, ty)
			case c.st.imageSmoothingQuality == "high":
				s = sampleBicubic(src, tx, ty)
			default:
				s = sample(src, tx, ty)
			}
			i := layer.PixOffset(px, py)
			for k := 0; k < 4; k++ {
				layer.Pix[i+k] = uint8(math.Max(0, math.Min(255, s[k]*c.st.alpha+0.5)))
			}
		}
	}
	c.drawLayer(layer)
}

// getImageData returns the straight-alpha RGBA bytes of the sw x sh
// rectangle at (sx, sy); pixels outside the bitmap are transparent black.
func (c *canvas2d) getImageData(sx, sy, sw, sh int) []byte {
	c.ensure()
	out := make([]byte, sw*sh*4)
	b := c.img.Bounds()
	for y := 0; y < sh; y++ {
		for x := 0; x < sw; x++ {
			p := image.Pt(sx+x, sy+y)
			if !p.In(b) {
				continue
			}
			i := c.img.PixOffset(p.X, p.Y)
			r, g, bl, a := uint32(c.img.Pix[i]), uint32(c.img.Pix[i+1]), uint32(c.img.Pix[i+2]), uint32(c.img.Pix[i+3])
			if a == 0 {
				continue
			}
			o := (y*sw + x) * 4
			if a != 255 {
				r, g, bl = min(255, (r*255+a/2)/a), min(255, (g*255+a/2)/a), min(255, (bl*255+a/2)/a)
			}
			out[o], out[o+1], out[o+2], out[o+3] = uint8(r), uint8(g), uint8(bl), uint8(a)
		}
	}
	return out
}

// putImageData writes the straight-alpha RGBA bytes data (w x h) at
// (dx, dy), replacing the pixels (no transform, alpha or compositing).
// Only the dirty rectangle (x, y, dw, dh) of the data is written.
func (c *canvas2d) putImageData(data []byte, w, h, dx, dy, x, y, dw, dh int) {
	c.ensure()
	b := c.img.Bounds()
	for yy := max(y, 0); yy < min(y+dh, h); yy++ {
		for xx := max(x, 0); xx < min(x+dw, w); xx++ {
			p := image.Pt(dx+xx, dy+yy)
			if !p.In(b) {
				continue
			}
			o := (yy*w + xx) * 4
			a := uint32(data[o+3])
			i := c.img.PixOffset(p.X, p.Y)
			c.img.Pix[i] = uint8((uint32(data[o])*a + 127) / 255)
			c.img.Pix[i+1] = uint8((uint32(data[o+1])*a + 127) / 255)
			c.img.Pix[i+2] = uint8((uint32(data[o+2])*a + 127) / 255)
			c.img.Pix[i+3] = uint8(a)
		}
	}
	c.dirty = true
}
