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

	"golang.org/x/image/vector"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/fontcfg"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// This file is the bitmap side of Canvas 2D (Issue #224, stage 1): state,
// path building, filling and stroking, text, image drawing and pixel access.
// It knows nothing about goja; canvas_goja.go binds it to JavaScript.
//
// Simplifications: paths are flattened to polylines in device space as they
// are built (the current transform applies at construction time, as in the
// specification), strokes use the transform's mean scale for the line width
// (a non-uniform scale does not make the line anisotropic), fills always
// use the nonzero rule, and clipping, dashes, gradients, patterns, shadows
// and compositing modes other than source-over are not implemented.

// maxCanvasPixels bounds the bitmap of one canvas (and one ImageData). A
// canvas larger than this gets an empty bitmap: drawing does nothing.
const maxCanvasPixels = 1 << 24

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
	fill, stroke color.NRGBA
	lineWidth    float64
	lineCap      string
	lineJoin     string
	miterLimit   float64
	alpha        float64
	font         string // as set, whitespace-normalized
	fontSize     float64
	fontFamilies []string
	bold, italic bool
	textAlign    string
	textBase     string
	tf           matrix
}

func defaultCanvasState() canvasState {
	return canvasState{
		fill:         color.NRGBA{A: 255},
		stroke:       color.NRGBA{A: 255},
		lineWidth:    1,
		lineCap:      "butt",
		lineJoin:     "miter",
		miterLimit:   10,
		alpha:        1,
		font:         "10px sans-serif",
		fontSize:     10,
		fontFamilies: []string{"sans-serif"},
		textAlign:    "start",
		textBase:     "alphabetic",
		tf:           identityMatrix,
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
	path       []subpath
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
	c.path = nil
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
// picks it up (see dom.CanvasBitmapAttr).
func (c *canvas2d) publish() {
	if !c.dirty {
		return
	}
	c.dirty = false
	uri, ok := c.dataURL()
	if !ok {
		delete(c.node.Attr, dom.CanvasBitmapAttr)
		return
	}
	if c.node.Attr == nil {
		c.node.Attr = map[string]string{}
	}
	c.node.Attr[dom.CanvasBitmapAttr] = uri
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

func (c *canvas2d) cur() *subpath {
	if len(c.path) == 0 {
		return nil
	}
	return &c.path[len(c.path)-1]
}

func (c *canvas2d) beginPath() {
	c.ensure()
	c.path = nil
}

func (c *canvas2d) moveTo(x, y float64) {
	c.ensure()
	c.path = append(c.path, subpath{pts: []pt{c.st.tf.apply(x, y)}})
}

func (c *canvas2d) lineTo(x, y float64) {
	c.ensure()
	p := c.st.tf.apply(x, y)
	if s := c.cur(); s != nil {
		s.pts = append(s.pts, p)
		return
	}
	c.path = append(c.path, subpath{pts: []pt{p}})
}

// begin makes sure the path has a current subpath, starting one at (x, y)
// if not, and returns the current point (device space).
func (c *canvas2d) begin(x, y float64) pt {
	if c.cur() == nil {
		c.path = append(c.path, subpath{pts: []pt{c.st.tf.apply(x, y)}})
	}
	s := c.cur()
	return s.pts[len(s.pts)-1]
}

func (c *canvas2d) closePath() {
	c.ensure()
	s := c.cur()
	if s == nil {
		return
	}
	s.closed = true
	start := s.pts[0]
	c.path = append(c.path, subpath{pts: []pt{start}})
}

func (c *canvas2d) quadraticCurveTo(cpx, cpy, x, y float64) {
	c.ensure()
	p0 := c.begin(cpx, cpy)
	p1, p2 := c.st.tf.apply(cpx, cpy), c.st.tf.apply(x, y)
	s := c.cur()
	s.pts = flattenQuad(p0, p1, p2, s.pts)
}

func (c *canvas2d) bezierCurveTo(c1x, c1y, c2x, c2y, x, y float64) {
	c.ensure()
	p0 := c.begin(c1x, c1y)
	p1, p2, p3 := c.st.tf.apply(c1x, c1y), c.st.tf.apply(c2x, c2y), c.st.tf.apply(x, y)
	s := c.cur()
	s.pts = flattenCubic(p0, p1, p2, p3, s.pts)
}

func (c *canvas2d) rect(x, y, w, h float64) {
	c.moveTo(x, y)
	c.lineTo(x+w, y)
	c.lineTo(x+w, y+h)
	c.lineTo(x, y+h)
	c.closePath()
}

// ellipse adds an elliptical arc centered at (x, y), user space. The
// caller has rejected negative radii.
func (c *canvas2d) ellipse(x, y, rx, ry, rot, a0, a1 float64, ccw bool) {
	c.ensure()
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
		return c.st.tf.apply(x+ex*cr-ey*sr, y+ex*sr+ey*cr)
	}
	start := at(a0)
	if s := c.cur(); s != nil {
		s.pts = append(s.pts, start)
	} else {
		c.path = append(c.path, subpath{pts: []pt{start}})
	}
	n := arcSegments(math.Abs(sweep), math.Max(rx, ry)*math.Sqrt(math.Abs(c.st.tf.det())))
	s := c.cur()
	for i := 1; i <= n; i++ {
		s.pts = append(s.pts, at(a0+sweep*float64(i)/float64(n)))
	}
}

// arcTo adds the arc of radius r tangent to the lines (current point to
// (x1, y1)) and ((x1, y1) to (x2, y2)). The caller has rejected r < 0.
func (c *canvas2d) arcTo(x1, y1, x2, y2, r float64) {
	c.ensure()
	cur := c.begin(x1, y1)
	inv, ok := c.st.tf.invert()
	if !ok {
		c.lineTo(x1, y1)
		return
	}
	p0 := inv.apply(cur.x, cur.y)
	v0 := pt{p0.x - x1, p0.y - y1}
	v1 := pt{x2 - x1, y2 - y1}
	l0, l1 := math.Hypot(v0.x, v0.y), math.Hypot(v1.x, v1.y)
	cross := v0.x*v1.y - v0.y*v1.x
	if l0 == 0 || l1 == 0 || r == 0 || math.Abs(cross) < 1e-12*l0*l1 {
		c.lineTo(x1, y1)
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
	c.lineTo(t0.x, t0.y)
	c.ellipse(ctr.x, ctr.y, r, r, 0, a0, a0+d, d < 0)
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

// withAlpha applies globalAlpha to col.
func (c *canvas2d) withAlpha(col color.NRGBA) image.Image {
	col.A = uint8(float64(col.A)*c.st.alpha + 0.5)
	return image.NewUniform(col)
}

// paint rasterizes the polygons (device space, nonzero winding) and draws
// src through the coverage with op.
func (c *canvas2d) paint(src image.Image, op draw.Op, polys [][]pt) {
	b := c.img.Bounds()
	if b.Empty() {
		return
	}
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, poly := range polys {
		for _, p := range poly {
			x, y := clampCoord(p.x), clampCoord(p.y)
			minX, maxX = math.Min(minX, x), math.Max(maxX, x)
			minY, maxY = math.Min(minY, y), math.Max(maxY, y)
		}
	}
	if minX > maxX {
		return
	}
	box := image.Rect(int(math.Floor(minX)), int(math.Floor(minY)), int(math.Ceil(maxX)), int(math.Ceil(maxY))).Intersect(b)
	if box.Empty() {
		return
	}
	var z vector.Rasterizer
	z.Reset(box.Dx(), box.Dy())
	z.DrawOp = op
	ox, oy := float64(box.Min.X), float64(box.Min.Y)
	drew := false
	for _, poly := range polys {
		if len(poly) < 3 {
			continue
		}
		for i, p := range poly {
			x, y := float32(clampCoord(p.x)-ox), float32(clampCoord(p.y)-oy)
			if i == 0 {
				z.MoveTo(x, y)
			} else {
				z.LineTo(x, y)
			}
		}
		z.ClosePath()
		drew = true
	}
	if !drew {
		return
	}
	z.Draw(c.img, box, src, image.Point{})
	c.dirty = true
}

// rectPoly returns the transformed corners of a user-space rectangle.
func (c *canvas2d) rectPoly(x, y, w, h float64) []pt {
	m := c.st.tf
	return []pt{m.apply(x, y), m.apply(x+w, y), m.apply(x+w, y+h), m.apply(x, y+h)}
}

func (c *canvas2d) fillRect(x, y, w, h float64) {
	c.ensure()
	c.paint(c.withAlpha(c.st.fill), draw.Over, [][]pt{c.rectPoly(x, y, w, h)})
}

func (c *canvas2d) clearRect(x, y, w, h float64) {
	c.ensure()
	c.paint(image.Transparent, draw.Src, [][]pt{c.rectPoly(x, y, w, h)})
}

func (c *canvas2d) strokeRect(x, y, w, h float64) {
	c.ensure()
	c.strokePaths([]subpath{{pts: c.rectPoly(x, y, w, h), closed: true}}, c.st.stroke)
}

func (c *canvas2d) fill() {
	c.ensure()
	polys := make([][]pt, 0, len(c.path))
	for _, s := range c.path {
		polys = append(polys, s.pts)
	}
	c.paint(c.withAlpha(c.st.fill), draw.Over, polys)
}

func (c *canvas2d) stroke() {
	c.ensure()
	c.strokePaths(c.path, c.st.stroke)
}

// strokePaths strokes the subpaths in col with the current line settings.
func (c *canvas2d) strokePaths(paths []subpath, col color.NRGBA) {
	hw := c.st.lineWidth * math.Sqrt(math.Abs(c.st.tf.det())) / 2
	if !(hw > 0) {
		return
	}
	var polys [][]pt
	for _, s := range paths {
		polys = appendStroke(polys, s, hw, c.st.lineCap, c.st.lineJoin, c.st.miterLimit)
	}
	c.paint(c.withAlpha(col), draw.Over, polys)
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
	subs := c.textPaths(s, x, y, maxWidth)
	polys := make([][]pt, 0, len(subs))
	for _, sp := range subs {
		polys = append(polys, sp.pts)
	}
	c.paint(c.withAlpha(c.st.fill), draw.Over, polys)
}

func (c *canvas2d) strokeText(s string, x, y, maxWidth float64) {
	c.ensure()
	c.strokePaths(c.textPaths(s, x, y, maxWidth), c.st.stroke)
}

// --- images and pixels ---

// toRGBA copies img into a new premultiplied bitmap whose origin is (0, 0).
func toRGBA(img image.Image) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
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
	if src == c.img {
		src = toRGBA(src)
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
			s := sample(src, tx, ty)
			a := s[3] / 255 * c.st.alpha
			i := c.img.PixOffset(px, py)
			for k := 0; k < 3; k++ {
				v := s[k]*c.st.alpha + float64(c.img.Pix[i+k])*(1-a)
				c.img.Pix[i+k] = uint8(math.Max(0, math.Min(255, v+0.5)))
			}
			v := a*255 + float64(c.img.Pix[i+3])*(1-a)
			c.img.Pix[i+3] = uint8(math.Max(0, math.Min(255, v+0.5)))
		}
	}
	c.dirty = true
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
