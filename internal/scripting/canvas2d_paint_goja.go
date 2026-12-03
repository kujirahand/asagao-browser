//go:build asagao_js

package scripting

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"sort"

	"golang.org/x/image/vector"
)

// This file is the painting pipeline of Canvas 2D (Issue #224, stage 2):
// pixel sources (solid colors, gradients, patterns), the coverage mask of a
// shape, clipping, shadows and compositing. Everything a draw call paints
// goes through paint (shapes and text) or drawLayer (images):
//
//	coverage mask x source -> layer -> [shadow layer] -> composite onto the bitmap
//
// The layer is premultiplied and already scaled by globalAlpha; the clip
// and the composite operation are applied when it is combined with the
// bitmap, so operations such as source-in clear the area outside the shape
// (inside the clip) the way browsers do.

// pixSrc returns the premultiplied color a fill or stroke style paints at
// the device pixel (x, y).
type pixSrc func(x, y int) color.RGBA

func premul(c color.NRGBA) color.RGBA {
	a := uint32(c.A)
	return color.RGBA{
		R: uint8((uint32(c.R)*a + 127) / 255),
		G: uint8((uint32(c.G)*a + 127) / 255),
		B: uint8((uint32(c.B)*a + 127) / 255),
		A: c.A,
	}
}

func solidSource(col color.NRGBA) pixSrc {
	p := premul(col)
	return func(int, int) color.RGBA { return p }
}

// paintStyle is a fillStyle or strokeStyle: a color, a gradient or a
// pattern (grad and pat are nil for a color).
type paintStyle struct {
	col  color.NRGBA
	grad *canvasGradient
	pat  *canvasPattern
}

// styleSource returns the pixel source for p under the current transform,
// or nil when nothing can be painted with it (a gradient without stops or
// with no extent, a singular transform).
func (c *canvas2d) styleSource(p paintStyle) pixSrc {
	switch {
	case p.grad != nil:
		return p.grad.source(c.st.tf)
	case p.pat != nil:
		return p.pat.source(c.st.tf)
	}
	return solidSource(p.col)
}

// --- gradients ---

const (
	gradLinear = iota
	gradRadial
	gradConic
)

type gradStop struct {
	off float64
	col color.NRGBA
}

// canvasGradient is a CanvasGradient. p holds x0 y0 x1 y1 (linear),
// x0 y0 r0 x1 y1 r1 (radial) or angle x y (conic), in the user space that is
// current when the gradient is painted.
type canvasGradient struct {
	kind  int
	p     [6]float64
	stops []gradStop
	// handle is the JavaScript object of the gradient, kept so that
	// reading fillStyle gives back the same object.
	handle any
}

// addStop inserts a color stop after those with an offset up to off, so
// stops with equal offsets keep their insertion order.
func (g *canvasGradient) addStop(off float64, col color.NRGBA) {
	i := len(g.stops)
	for i > 0 && g.stops[i-1].off > off {
		i--
	}
	g.stops = append(g.stops, gradStop{})
	copy(g.stops[i+1:], g.stops[i:])
	g.stops[i] = gradStop{off, col}
}

// colorAt returns the premultiplied color at offset t (clamped to the first
// and last stop), interpolating between premultiplied stop colors.
func (g *canvasGradient) colorAt(t float64) color.RGBA {
	n := len(g.stops)
	if n == 0 {
		return color.RGBA{}
	}
	if t <= g.stops[0].off {
		return premul(g.stops[0].col)
	}
	if t >= g.stops[n-1].off {
		return premul(g.stops[n-1].col)
	}
	for i := 1; i < n; i++ {
		if t >= g.stops[i].off {
			continue
		}
		a, b := g.stops[i-1], g.stops[i]
		f := (t - a.off) / (b.off - a.off)
		pa, pb := premul(a.col), premul(b.col)
		mix := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*f + 0.5) }
		return color.RGBA{mix(pa.R, pb.R), mix(pa.G, pb.G), mix(pa.B, pb.B), mix(pa.A, pb.A)}
	}
	return premul(g.stops[n-1].col)
}

// source returns the pixel source of the gradient under the transform tf.
func (g *canvasGradient) source(tf matrix) pixSrc {
	inv, ok := tf.invert()
	if !ok || len(g.stops) == 0 {
		return nil
	}
	user := func(x, y int) pt { return inv.apply(float64(x)+0.5, float64(y)+0.5) }
	switch g.kind {
	case gradLinear:
		x0, y0 := g.p[0], g.p[1]
		dx, dy := g.p[2]-x0, g.p[3]-y0
		d2 := dx*dx + dy*dy
		if d2 == 0 {
			return nil
		}
		return func(px, py int) color.RGBA {
			u := user(px, py)
			return g.colorAt(((u.x-x0)*dx + (u.y-y0)*dy) / d2)
		}
	case gradRadial:
		x0, y0, r0 := g.p[0], g.p[1], g.p[2]
		cdx, cdy, dr := g.p[3]-x0, g.p[4]-y0, g.p[5]-r0
		a := cdx*cdx + cdy*cdy - dr*dr
		return func(px, py int) color.RGBA {
			u := user(px, py)
			pcx, pcy := u.x-x0, u.y-y0
			// The circle at parameter s has center c0 + s*dc and radius
			// r0 + s*dr; the point lies on it where a*s^2 - 2*b*s + c = 0.
			// The largest s with a non-negative radius wins.
			b := pcx*cdx + pcy*cdy + r0*dr
			c := pcx*pcx + pcy*pcy - r0*r0
			if math.Abs(a) < 1e-12 {
				if b == 0 || r0+c/(2*b)*dr < 0 {
					return color.RGBA{}
				}
				return g.colorAt(c / (2 * b))
			}
			disc := b*b - a*c
			if disc < 0 {
				return color.RGBA{}
			}
			sq := math.Sqrt(disc)
			s1, s2 := (b+sq)/a, (b-sq)/a
			if s1 < s2 {
				s1, s2 = s2, s1
			}
			switch {
			case r0+s1*dr >= 0:
				return g.colorAt(s1)
			case r0+s2*dr >= 0:
				return g.colorAt(s2)
			}
			return color.RGBA{}
		}
	}
	start, cx, cy := g.p[0], g.p[1], g.p[2]
	return func(px, py int) color.RGBA {
		u := user(px, py)
		t := (math.Atan2(u.y-cy, u.x-cx) - start) / (2 * math.Pi)
		return g.colorAt(t - math.Floor(t))
	}
}

// --- patterns ---

// canvasPattern is a CanvasPattern: a snapshot of the source bitmap and its
// repetition. One bitmap pixel is one user-space unit; sampling is
// nearest-neighbour.
type canvasPattern struct {
	img        *image.RGBA
	repX, repY bool
	tf         matrix
	handle     any
}

func (p *canvasPattern) source(tf matrix) pixSrc {
	inv, ok := tf.mul(p.tf).invert()
	w, h := p.img.Bounds().Dx(), p.img.Bounds().Dy()
	if !ok || w == 0 || h == 0 {
		return nil
	}
	wrap := func(v float64, n int, rep bool) (int, bool) {
		if math.Abs(v) > 1e9 {
			return 0, false
		}
		i := int(math.Floor(v))
		if rep {
			i %= n
			if i < 0 {
				i += n
			}
			return i, true
		}
		return i, i >= 0 && i < n
	}
	return func(px, py int) color.RGBA {
		u := inv.apply(float64(px)+0.5, float64(py)+0.5)
		tx, okx := wrap(u.x, w, p.repX)
		ty, oky := wrap(u.y, h, p.repY)
		if !okx || !oky {
			return color.RGBA{}
		}
		i := p.img.PixOffset(tx, ty)
		return color.RGBA{p.img.Pix[i], p.img.Pix[i+1], p.img.Pix[i+2], p.img.Pix[i+3]}
	}
}

// --- coverage, painting and clearing ---

// coverage rasterizes the polygons (device space, nonzero or even-odd
// winding) into a mask over their bounding box clipped to the bitmap. It
// returns nil when there is nothing to draw.
func (c *canvas2d) coverage(polys [][]pt, evenOdd bool) *image.Alpha {
	b := c.img.Bounds()
	if b.Empty() {
		return nil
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
		return nil
	}
	box := image.Rect(int(math.Floor(minX)), int(math.Floor(minY)), int(math.Ceil(maxX)), int(math.Ceil(maxY))).Intersect(b)
	if box.Empty() {
		return nil
	}
	if evenOdd {
		return coverageEvenOdd(polys, box)
	}
	var z vector.Rasterizer
	z.Reset(box.Dx(), box.Dy())
	z.DrawOp = draw.Src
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
		return nil
	}
	mask := image.NewAlpha(box)
	z.Draw(mask, box, image.Opaque, image.Point{})
	return mask
}

// coverageEvenOdd rasterizes polys over box using the even-odd rule with
// 8x vertical scanline supersampling and exact horizontal span coverage.
func coverageEvenOdd(polys [][]pt, box image.Rectangle) *image.Alpha {
	type edge struct{ a, b pt }
	var edges []edge
	for _, poly := range polys {
		n := len(poly)
		if n < 3 {
			continue
		}
		for i := 0; i < n; i++ {
			p0, p1 := poly[i], poly[(i+1)%n]
			a := pt{clampCoord(p0.x), clampCoord(p0.y)}
			b := pt{clampCoord(p1.x), clampCoord(p1.y)}
			if a.y == b.y {
				continue
			}
			edges = append(edges, edge{a, b})
		}
	}
	if len(edges) == 0 {
		return nil
	}
	const subSamples = 8
	mask := image.NewAlpha(box)
	rowCov := make([]float64, box.Dx())
	var xs []float64
	minX, maxX := float64(box.Min.X), float64(box.Max.X)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		clear(rowCov)
		for s := 0; s < subSamples; s++ {
			ys := float64(y) + (float64(s)+0.5)/float64(subSamples)
			xs = xs[:0]
			for _, e := range edges {
				if (e.a.y <= ys) == (e.b.y <= ys) {
					continue
				}
				x := e.a.x + (ys-e.a.y)/(e.b.y-e.a.y)*(e.b.x-e.a.x)
				xs = append(xs, x)
			}
			sort.Float64s(xs)
			for i := 0; i+1 < len(xs); i += 2 {
				x0, x1 := xs[i], xs[i+1]
				if x1 <= minX || x0 >= maxX {
					continue
				}
				if x0 < minX {
					x0 = minX
				}
				if x1 > maxX {
					x1 = maxX
				}
				px0, px1 := int(math.Floor(x0)), int(math.Floor(x1))
				if px0 == px1 {
					if px0 < box.Max.X {
						rowCov[px0-box.Min.X] += x1 - x0
					}
					continue
				}
				rowCov[px0-box.Min.X] += float64(px0+1) - x0
				for px := px0 + 1; px < px1; px++ {
					rowCov[px-box.Min.X] += 1
				}
				if px1 < box.Max.X {
					rowCov[px1-box.Min.X] += x1 - float64(px1)
				}
			}
		}
		for dx, cov := range rowCov {
			if cov > 0 {
				v := int(math.Round(cov / float64(subSamples) * 255))
				if v > 255 {
					v = 255
				}
				mask.Pix[mask.PixOffset(box.Min.X+dx, y)] = uint8(v)
			}
		}
	}
	return mask
}

// paint draws src through the polygons' coverage with globalAlpha, the
// clip, the shadow and the composite operation. A nil src draws nothing.
func (c *canvas2d) paint(src pixSrc, polys [][]pt, evenOdd bool) {
	if src == nil {
		return
	}
	mask := c.coverage(polys, evenOdd)
	if mask == nil {
		return
	}
	box := mask.Rect
	layer := image.NewRGBA(box)
	alpha := int(c.st.alpha*255 + 0.5)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			m := int(mask.Pix[mask.PixOffset(x, y)])
			if m == 0 {
				continue
			}
			s := src(x, y)
			k := m * alpha
			i := layer.PixOffset(x, y)
			layer.Pix[i] = uint8((int(s.R)*k + 32512) / 65025)
			layer.Pix[i+1] = uint8((int(s.G)*k + 32512) / 65025)
			layer.Pix[i+2] = uint8((int(s.B)*k + 32512) / 65025)
			layer.Pix[i+3] = uint8((int(s.A)*k + 32512) / 65025)
		}
	}
	c.drawLayer(layer)
}

// clearPolys makes the polygons' area transparent. As in browsers it
// obeys the clip but ignores the composite operation, globalAlpha and the
// shadow.
func (c *canvas2d) clearPolys(polys [][]pt) {
	mask := c.coverage(polys, false)
	if mask == nil {
		return
	}
	for y := mask.Rect.Min.Y; y < mask.Rect.Max.Y; y++ {
		for x := mask.Rect.Min.X; x < mask.Rect.Max.X; x++ {
			m := int(mask.Pix[mask.PixOffset(x, y)])
			if c.st.clip != nil {
				m = (m*int(c.st.clip.Pix[c.st.clip.PixOffset(x, y)]) + 127) / 255
			}
			if m == 0 {
				continue
			}
			keep := 255 - m
			i := c.img.PixOffset(x, y)
			for k := 0; k < 4; k++ {
				c.img.Pix[i+k] = uint8((int(c.img.Pix[i+k])*keep + 127) / 255)
			}
		}
	}
	c.dirty = true
}

// --- clipping ---

// clipSubs intersects the clip region with the area of the subpaths
// (nonzero or even-odd rule). An empty path clips everything. The mask is
// replaced, not edited, so states saved earlier keep their own clip.
func (c *canvas2d) clipSubs(subs []subpath, evenOdd bool) {
	c.ensure()
	b := c.img.Bounds()
	if b.Empty() {
		return
	}
	polys := make([][]pt, 0, len(subs))
	for _, s := range subs {
		polys = append(polys, s.pts)
	}
	next := image.NewAlpha(b)
	if mask := c.coverage(polys, evenOdd); mask != nil {
		for y := mask.Rect.Min.Y; y < mask.Rect.Max.Y; y++ {
			for x := mask.Rect.Min.X; x < mask.Rect.Max.X; x++ {
				m := int(mask.Pix[mask.PixOffset(x, y)])
				if c.st.clip != nil {
					m = (m*int(c.st.clip.Pix[c.st.clip.PixOffset(x, y)]) + 127) / 255
				}
				next.Pix[next.PixOffset(x, y)] = uint8(m)
			}
		}
	}
	c.st.clip = next
}

// --- shadows ---

func (c *canvas2d) shadowActive() bool {
	s := &c.st
	return s.shadowColor.A != 0 && (s.shadowBlur != 0 || s.shadowX != 0 || s.shadowY != 0)
}

// shadowLayer builds the shadow of layer: its alpha blurred (three box
// blurs approximate a Gaussian of sigma = shadowBlur / 2), moved by the
// offset (in device pixels, rounded) and painted in the shadow color. It
// returns nil when the shadow falls outside the bitmap.
func (c *canvas2d) shadowLayer(layer *image.RGBA) *image.RGBA {
	st := &c.st
	r := 0
	if sigma := st.shadowBlur / 2; sigma > 0 {
		// Width of one box of the three-box Gaussian approximation.
		d := int(math.Min(math.Floor(sigma*3*math.Sqrt(2*math.Pi)/4+0.5), 1000))
		if d%2 == 0 {
			d++
		}
		if d > 1 {
			r = (d - 1) / 2
		}
	}
	pad := 3*r + 1
	// The padded plane must stay within a memory budget: a large blur
	// on a thin, wide layer would otherwise allocate orders of
	// magnitude more than the canvas itself (a 16777216x1 canvas with
	// blur 30 would need a ~50 GB plane). Shrink the blur radius —
	// never the geometry — until the plane fits.
	const shadowPlaneBudget = 4 * maxCanvasPixels
	lw, lh := layer.Rect.Dx(), layer.Rect.Dy()
	for r > 0 && (lw+2*pad)*(lh+2*pad) > shadowPlaneBudget {
		r--
		pad = 3*r + 1
	}
	dx := int(math.Round(clampCoord(st.shadowX)))
	dy := int(math.Round(clampCoord(st.shadowY)))
	pr := layer.Rect.Inset(-pad)
	sr := pr.Add(image.Pt(dx, dy)).Intersect(c.img.Bounds())
	if sr.Empty() {
		return nil
	}
	w, h := pr.Dx(), pr.Dy()
	plane := make([]uint8, w*h)
	for y := layer.Rect.Min.Y; y < layer.Rect.Max.Y; y++ {
		for x := layer.Rect.Min.X; x < layer.Rect.Max.X; x++ {
			plane[(y-pr.Min.Y)*w+x-pr.Min.X] = layer.Pix[layer.PixOffset(x, y)+3]
		}
	}
	blurAlpha(plane, w, h, r)
	sc := st.shadowColor
	out := image.NewRGBA(sr)
	for y := sr.Min.Y; y < sr.Max.Y; y++ {
		for x := sr.Min.X; x < sr.Max.X; x++ {
			a := int(plane[(y-dy-pr.Min.Y)*w+x-dx-pr.Min.X])
			if a == 0 {
				continue
			}
			k := a * int(sc.A)
			i := out.PixOffset(x, y)
			out.Pix[i] = uint8((int(sc.R)*k + 32512) / 65025)
			out.Pix[i+1] = uint8((int(sc.G)*k + 32512) / 65025)
			out.Pix[i+2] = uint8((int(sc.B)*k + 32512) / 65025)
			out.Pix[i+3] = uint8((k + 127) / 255)
		}
	}
	return out
}

// blurAlpha blurs a w x h alpha plane in place with three box blurs of
// radius r in each direction (nothing for r <= 0).
func blurAlpha(pix []uint8, w, h, r int) {
	if r <= 0 {
		return
	}
	tmp := make([]uint8, len(pix))
	for pass := 0; pass < 3; pass++ {
		boxPass(tmp, pix, w, h, r, true)
		boxPass(pix, tmp, w, h, r, false)
	}
}

// boxPass writes into dst the box average (radius r, zero outside the
// plane) of src along rows or columns.
func boxPass(dst, src []uint8, w, h, r int, horizontal bool) {
	lines, length, lineStep, step := h, w, w, 1
	if !horizontal {
		lines, length, lineStep, step = w, h, 1, w
	}
	win := 2*r + 1
	for l := 0; l < lines; l++ {
		base := l * lineStep
		sum := 0
		for i := 0; i <= r && i < length; i++ {
			sum += int(src[base+i*step])
		}
		for i := 0; i < length; i++ {
			dst[base+i*step] = uint8((sum + win/2) / win)
			if j := i + r + 1; j < length {
				sum += int(src[base+j*step])
			}
			if j := i - r; j >= 0 {
				sum -= int(src[base+j*step])
			}
		}
	}
}

// --- compositing ---

// drawLayer draws the layer's shadow, if the context has one, and then the
// layer itself with the composite operation.
func (c *canvas2d) drawLayer(layer *image.RGBA) {
	if c.shadowActive() {
		if sh := c.shadowLayer(layer); sh != nil {
			c.composite(sh)
		}
	}
	c.composite(layer)
}

// composite combines the premultiplied layer with the bitmap using
// globalCompositeOperation, limited by the clip. For operations whose
// result differs from the destination even where the source is transparent
// (source-in, source-out, destination-in, destination-atop, copy) the whole
// bitmap is processed.
func (c *canvas2d) composite(layer *image.RGBA) {
	b := c.img.Bounds()
	f, everywhere := compositeFunc(c.st.comp)
	region := layer.Rect.Intersect(b)
	if everywhere {
		region = b
	}
	clip := c.st.clip
	for y := region.Min.Y; y < region.Max.Y; y++ {
		for x := region.Min.X; x < region.Max.X; x++ {
			var s [4]float64
			if (image.Point{X: x, Y: y}).In(layer.Rect) {
				i := layer.PixOffset(x, y)
				s = [4]float64{float64(layer.Pix[i]) / 255, float64(layer.Pix[i+1]) / 255, float64(layer.Pix[i+2]) / 255, float64(layer.Pix[i+3]) / 255}
			}
			if s[3] == 0 && !everywhere {
				continue
			}
			k := 1.0
			if clip != nil {
				ci := clip.Pix[clip.PixOffset(x, y)]
				if ci == 0 {
					continue
				}
				k = float64(ci) / 255
			}
			di := c.img.PixOffset(x, y)
			d := [4]float64{float64(c.img.Pix[di]) / 255, float64(c.img.Pix[di+1]) / 255, float64(c.img.Pix[di+2]) / 255, float64(c.img.Pix[di+3]) / 255}
			r := f(s, d)
			for j := range r {
				v := d[j] + (r[j]-d[j])*k
				c.img.Pix[di+j] = uint8(math.Max(0, math.Min(255, v*255+0.5)))
			}
		}
	}
	c.dirty = true
}

// blendFuncs are the separable blend modes: B(backdrop, source) on
// unpremultiplied channel values.
var blendFuncs = map[string]func(cb, cs float64) float64{
	"multiply":   func(cb, cs float64) float64 { return cb * cs },
	"screen":     func(cb, cs float64) float64 { return cb + cs - cb*cs },
	"overlay":    func(cb, cs float64) float64 { return hardLight(cs, cb) },
	"darken":     math.Min,
	"lighten":    math.Max,
	"hard-light": hardLight,
	"color-dodge": func(cb, cs float64) float64 {
		switch {
		case cb == 0:
			return 0
		case cs == 1:
			return 1
		}
		return math.Min(1, cb/(1-cs))
	},
	"color-burn": func(cb, cs float64) float64 {
		switch {
		case cb == 1:
			return 1
		case cs == 0:
			return 0
		}
		return 1 - math.Min(1, (1-cb)/cs)
	},
	"soft-light": func(cb, cs float64) float64 {
		if cs <= 0.5 {
			return cb - (1-2*cs)*cb*(1-cb)
		}
		var d float64
		if cb <= 0.25 {
			d = ((16*cb-12)*cb + 4) * cb
		} else {
			d = math.Sqrt(cb)
		}
		return cb + (2*cs-1)*(d-cb)
	},
	"difference": func(cb, cs float64) float64 { return math.Abs(cb - cs) },
	"exclusion":  func(cb, cs float64) float64 { return cb + cs - 2*cb*cs },
}

func hardLight(cb, cs float64) float64 {
	if cs <= 0.5 {
		return cb * 2 * cs
	}
	s := 2*cs - 1
	return cb + s - cb*s
}

// Non-separable blend modes (W3C Compositing and Blending Level 1).
func lumColor(c [3]float64) float64 {
	return 0.3*c[0] + 0.59*c[1] + 0.11*c[2]
}

func clipColor(c [3]float64) [3]float64 {
	l := lumColor(c)
	n := math.Min(c[0], math.Min(c[1], c[2]))
	x := math.Max(c[0], math.Max(c[1], c[2]))
	if n < 0 {
		for i := range c {
			c[i] = l + ((c[i]-l)*l)/(l-n)
		}
	}
	if x > 1 {
		for i := range c {
			c[i] = l + ((c[i]-l)*(1-l))/(x-l)
		}
	}
	return c
}

func setLum(c [3]float64, l float64) [3]float64 {
	d := l - lumColor(c)
	return clipColor([3]float64{c[0] + d, c[1] + d, c[2] + d})
}

func satColor(c [3]float64) float64 {
	return math.Max(c[0], math.Max(c[1], c[2])) - math.Min(c[0], math.Min(c[1], c[2]))
}

func setSat(c [3]float64, s float64) [3]float64 {
	iMin, iMid, iMax := 0, 1, 2
	if c[iMin] > c[iMid] {
		iMin, iMid = iMid, iMin
	}
	if c[iMid] > c[iMax] {
		iMid, iMax = iMax, iMid
	}
	if c[iMin] > c[iMid] {
		iMin, iMid = iMid, iMin
	}
	if c[iMax] > c[iMin] {
		c[iMid] = ((c[iMid] - c[iMin]) * s) / (c[iMax] - c[iMin])
		c[iMax] = s
	} else {
		c[iMid] = 0
		c[iMax] = 0
	}
	c[iMin] = 0
	return c
}

var nonSeparableBlendFuncs = map[string]func(cb, cs [3]float64) [3]float64{
	"hue":        func(cb, cs [3]float64) [3]float64 { return setLum(setSat(cs, satColor(cb)), lumColor(cb)) },
	"saturation": func(cb, cs [3]float64) [3]float64 { return setLum(setSat(cb, satColor(cs)), lumColor(cb)) },
	"color":      func(cb, cs [3]float64) [3]float64 { return setLum(cs, lumColor(cb)) },
	"luminosity": func(cb, cs [3]float64) [3]float64 { return setLum(cb, lumColor(cs)) },
}

// validCompositeOps lists every value the specification accepts for
// globalCompositeOperation.
var validCompositeOps = map[string]bool{
	"source-over": true, "source-in": true, "source-out": true, "source-atop": true,
	"destination-over": true, "destination-in": true, "destination-out": true, "destination-atop": true,
	"lighter": true, "copy": true, "xor": true,
	"multiply": true, "screen": true, "overlay": true, "darken": true, "lighten": true,
	"color-dodge": true, "color-burn": true, "hard-light": true, "soft-light": true,
	"difference": true, "exclusion": true,
	"hue": true, "saturation": true, "color": true, "luminosity": true,
}

// compositeFunc returns the pixel function of op on premultiplied RGBA in
// [0, 1], and whether it changes pixels outside the source shape. An
// operation that is not implemented acts as source-over.
func compositeFunc(op string) (f func(s, d [4]float64) [4]float64, everywhere bool) {
	// Porter-Duff: the result is s*fs + d*fd.
	pd := func(fac func(sa, da float64) (fs, fd float64)) func(s, d [4]float64) [4]float64 {
		return func(s, d [4]float64) [4]float64 {
			fs, fd := fac(s[3], d[3])
			var r [4]float64
			for i := range r {
				r[i] = math.Min(1, s[i]*fs+d[i]*fd)
			}
			return r
		}
	}
	switch op {
	case "source-in":
		return pd(func(_, da float64) (float64, float64) { return da, 0 }), true
	case "source-out":
		return pd(func(_, da float64) (float64, float64) { return 1 - da, 0 }), true
	case "source-atop":
		return pd(func(sa, da float64) (float64, float64) { return da, 1 - sa }), false
	case "destination-over":
		return pd(func(_, da float64) (float64, float64) { return 1 - da, 1 }), false
	case "destination-in":
		return pd(func(sa, _ float64) (float64, float64) { return 0, sa }), true
	case "destination-out":
		return pd(func(sa, _ float64) (float64, float64) { return 0, 1 - sa }), false
	case "destination-atop":
		return pd(func(sa, da float64) (float64, float64) { return 1 - da, sa }), true
	case "copy":
		return pd(func(float64, float64) (float64, float64) { return 1, 0 }), true
	case "xor":
		return pd(func(sa, da float64) (float64, float64) { return 1 - da, 1 - sa }), false
	case "lighter":
		return pd(func(float64, float64) (float64, float64) { return 1, 1 }), false
	}
	if blend, ok := blendFuncs[op]; ok {
		return func(s, d [4]float64) [4]float64 {
			sa, da := s[3], d[3]
			var r [4]float64
			for i := 0; i < 3; i++ {
				var cs, cd float64
				if sa > 0 {
					cs = s[i] / sa
				}
				if da > 0 {
					cd = d[i] / da
				}
				r[i] = math.Max(0, math.Min(1, (1-da)*s[i]+(1-sa)*d[i]+sa*da*blend(cd, cs)))
			}
			r[3] = sa + da - sa*da
			return r
		}, false
	}
	if blend, ok := nonSeparableBlendFuncs[op]; ok {
		return func(s, d [4]float64) [4]float64 {
			sa, da := s[3], d[3]
			var cs, cd [3]float64
			for i := 0; i < 3; i++ {
				if sa > 0 {
					cs[i] = s[i] / sa
				}
				if da > 0 {
					cd[i] = d[i] / da
				}
			}
			b := blend(cd, cs)
			var r [4]float64
			for i := 0; i < 3; i++ {
				r[i] = math.Max(0, math.Min(1, (1-da)*s[i]+(1-sa)*d[i]+sa*da*b[i]))
			}
			r[3] = sa + da - sa*da
			return r
		}, false
	}
	return pd(func(sa, _ float64) (float64, float64) { return 1, 1 - sa }), false
}

// --- point in path ---

// pointInSubs reports whether the device-space point (x, y) is inside the
// subpaths, each implicitly closed, by the nonzero or the even-odd rule.
func pointInSubs(subs []subpath, x, y float64, evenOdd bool) bool {
	polys := make([][]pt, 0, len(subs))
	for _, s := range subs {
		polys = append(polys, s.pts)
	}
	return pointInPolys(polys, x, y, evenOdd)
}

// pointInPolys reports whether the device-space point (x, y) is inside the
// polygons, each implicitly closed, by the nonzero or the even-odd rule.
func pointInPolys(polys [][]pt, x, y float64, evenOdd bool) bool {
	wind, crossings := 0, 0
	for _, poly := range polys {
		n := len(poly)
		if n < 3 {
			continue
		}
		for i := 0; i < n; i++ {
			a, b := poly[i], poly[(i+1)%n]
			if (a.y <= y) == (b.y <= y) {
				continue
			}
			// x of the edge where it crosses the horizontal line at y.
			cx := a.x + (y-a.y)/(b.y-a.y)*(b.x-a.x)
			if cx <= x {
				continue
			}
			crossings++
			if b.y > a.y {
				wind++
			} else {
				wind--
			}
		}
	}
	if evenOdd {
		return crossings%2 == 1
	}
	return wind != 0
}
