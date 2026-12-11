package layout

import (
	"image"
	"image/color"
	"math"

	"github.com/kujirahand/asagao-browser/internal/css"
)

// gradPrim builds a linear-gradient primitive. v1 paints the gradient over
// the whole padding box (the positioning area); background-size, -position
// and -repeat do not apply. The clip is the border box.
func gradPrim(vp css.Viewport, st *css.Style, boxX, boxY, boxW, boxH float64, bm boxm, rx, ry [4]float64) (prim, bool) {
	g := st.BackgroundGradient
	if g == nil || len(g.Stops) < 2 || !(boxW > 0) || !(boxH > 0) {
		return prim{}, false
	}
	// The gradient spans the background-origin box and is clipped to
	// the background-clip box (Issue #370 stage 3).
	padX, padY, padW, padH := bgBox(st.BackgroundOrigin, boxX, boxY, boxW, boxH, bm)
	if !(padW > 0) || !(padH > 0) {
		return prim{}, false
	}
	cx, cy, cw, ch, crx, cry := clipRect(st, boxX, boxY, boxW, boxH, bm, rx, ry)
	if !(cw > 0) || !(ch > 0) {
		return prim{}, false
	}
	fs := st.FontSize.Value
	p := prim{
		kind: pGradient,
		x:    cx, y: cy, w: cw, h: ch,
		rx: crx, ry: cry,
		gx: padX, gy: padY, gw: padW, gh: padH,
		gkind: g.Kind, grepeat: g.Repeating,
	}
	switch g.Kind {
	case css.GradRadial:
		p.gcx = g.PosX.ResolveVP(vp, fs, st.RemBase(), padW)
		p.gcy = g.PosY.ResolveVP(vp, fs, st.RemBase(), padH)
		p.grx, p.gry = radialRadii(vp, g, fs, st.RemBase(), p.gcx, p.gcy, padW, padH)
		if !(p.grx > 0) || !(p.gry > 0) {
			return prim{}, false
		}
		p.lineLen = p.grx
		p.stops = resolveGradientStops(vp, g.Stops, fs, st.RemBase(), p.lineLen)
	case css.GradConic:
		p.gcx = g.PosX.ResolveVP(vp, fs, st.RemBase(), padW)
		p.gcy = g.PosY.ResolveVP(vp, fs, st.RemBase(), padH)
		p.gfrom = g.From * math.Pi / 180
		// Stop positions are percentages of the turn: line length 1.
		p.lineLen = 1
		p.stops = resolveGradientStops(vp, g.Stops, fs, st.RemBase(), p.lineLen)
	default:
		vx, vy, lineLen := gradientGeometry(g, padW, padH)
		if !(lineLen > 0) {
			return prim{}, false
		}
		p.vx, p.vy, p.lineLen = vx, vy, lineLen
		p.stops = resolveGradientStops(vp, g.Stops, fs, st.RemBase(), lineLen)
	}
	return p, true
}

// radialRadii returns the horizontal and vertical radii of a radial
// gradient centered at (cx, cy) in a w × h area (CSS Images 3 §3.2). A
// circle has equal radii. Degenerate (zero) radii become a tiny positive
// value, so the area is painted with the last stop color.
func radialRadii(vp css.Viewport, g *css.Gradient, fs, rootFS, cx, cy, w, h float64) (rx, ry float64) {
	const tiny = 1e-3
	defer func() {
		rx, ry = max(rx, tiny), max(ry, tiny)
	}()
	if g.HasSize {
		rx = g.SizeX.ResolveVP(vp, fs, rootFS, w)
		if g.Circle {
			return rx, rx
		}
		return rx, g.SizeY.ResolveVP(vp, fs, rootFS, h)
	}
	dl, dr := math.Abs(cx), math.Abs(w-cx)
	dt, db := math.Abs(cy), math.Abs(h-cy)
	switch g.Extent {
	case css.RadialClosestSide:
		rx, ry = min(dl, dr), min(dt, db)
		if g.Circle {
			r := min(rx, ry)
			return r, r
		}
	case css.RadialFarthestSide:
		rx, ry = max(dl, dr), max(dt, db)
		if g.Circle {
			r := max(rx, ry)
			return r, r
		}
	case css.RadialClosestCorner:
		rx, ry = min(dl, dr), min(dt, db)
		if g.Circle {
			r := math.Hypot(rx, ry)
			return r, r
		}
		return rx * math.Sqrt2, ry * math.Sqrt2
	default: // farthest-corner
		rx, ry = max(dl, dr), max(dt, db)
		if g.Circle {
			r := math.Hypot(rx, ry)
			return r, r
		}
		return rx * math.Sqrt2, ry * math.Sqrt2
	}
	return rx, ry
}

// gradientGeometry returns the unit direction (screen coordinates, y down)
// and the gradient line length for a w × h area (CSS Images 3). An angle θ
// gives v = (sin θ, -cos θ). A corner direction is chosen so the 50% line
// passes through the two other corners: v = normalize(dx·h, dy·w) with dx, dy
// the signs toward the named corner.
func gradientGeometry(g *css.Gradient, w, h float64) (vx, vy, lineLen float64) {
	if g.Corner != 0 {
		dx, dy := 1.0, 1.0
		if g.Corner&css.GradCornerLeft != 0 {
			dx = -1
		}
		if g.Corner&css.GradCornerTop != 0 {
			dy = -1
		}
		n := math.Hypot(h, w)
		vx, vy = dx*h/n, dy*w/n
	} else {
		th := g.Angle * math.Pi / 180
		vx, vy = math.Sin(th), -math.Cos(th)
	}
	return vx, vy, w*math.Abs(vx) + h*math.Abs(vy)
}

// resolveGradientStops turns css stops into positions along the gradient
// line (0..1). Missing positions are spread evenly between their positioned
// neighbours (the first defaults to 0, the last to 1), lengths are divided by
// lineLen, and each stop is clamped to be no earlier than the one before.
func resolveGradientStops(vp css.Viewport, stops []css.GradientStop, fs, rootFS, lineLen float64) []GradientStopF {
	n := len(stops)
	pos := make([]float64, n)
	has := make([]bool, n)
	for i, s := range stops {
		if !s.HasPos {
			continue
		}
		has[i] = true
		if s.Pos.Unit == css.UnitPercent {
			pos[i] = s.Pos.Value / 100
		} else {
			pos[i] = s.Pos.ResolveVP(vp, fs, rootFS, 0) / lineLen
		}
	}
	if !has[0] {
		pos[0], has[0] = 0, true
	}
	if !has[n-1] {
		pos[n-1], has[n-1] = 1, true
	}
	// The CSS fixup clamps each positioned stop to the largest position
	// before it BEFORE unpositioned stops are spread: with
	// "red 60%, yellow 30%, lime, blue" the lime spreads between the
	// clamped yellow (60%) and blue (100%), landing at 80%, not at 65%.
	last := pos[0]
	for i := 1; i < n; i++ {
		if !has[i] {
			continue
		}
		if pos[i] < last {
			pos[i] = last
		} else {
			last = pos[i]
		}
	}
	for i := 1; i < n-1; {
		if has[i] {
			i++
			continue
		}
		j := i
		for !has[j] {
			j++
		}
		for k := i; k < j; k++ {
			pos[k] = pos[i-1] + (pos[j]-pos[i-1])*float64(k-i+1)/float64(j-i+1)
		}
		i = j
	}
	out := make([]GradientStopF, n)
	for i, s := range stops {
		if i > 0 && pos[i] < pos[i-1] {
			pos[i] = pos[i-1]
		}
		out[i] = GradientStopF{Pos: pos[i], Color: s.Color}
	}
	return out
}

// Frac returns the position along the gradient line (0 at the first stop's
// origin, 1 at the end) of the point (x, y) in page coordinates.
func (it GradientItem) Frac(x, y float64) float64 {
	switch it.Kind {
	case css.GradRadial:
		if !(it.RX > 0) || !(it.RY > 0) {
			return 0
		}
		dx := (x - (it.GradX + it.CX)) / it.RX
		dy := (y - (it.GradY + it.CY)) / it.RY
		return math.Hypot(dx, dy)
	case css.GradConic:
		// Clockwise angle from the top, as a fraction of the turn.
		dx, dy := x-(it.GradX+it.CX), y-(it.GradY+it.CY)
		f := (math.Atan2(dx, -dy) - it.From) / (2 * math.Pi)
		return f - math.Floor(f)
	}
	if !(it.LineLen > 0) {
		return 0
	}
	cx, cy := it.GradX+it.GradW/2, it.GradY+it.GradH/2
	return 0.5 + ((x-cx)*it.VX+(y-cy)*it.VY)/it.LineLen
}

// ColorAt returns the gradient color at fraction t. Colors are interpolated
// linearly as non-premultiplied RGBA and held constant outside the stops.
func (it GradientItem) ColorAt(t float64) color.NRGBA {
	s := it.Stops
	if len(s) == 0 {
		return color.NRGBA{}
	}
	if it.Repeat && len(s) >= 2 {
		// Repeat the stops over their own span.
		first := s[0].Pos
		span := s[len(s)-1].Pos - first
		if span == 0 {
			// A repeating gradient whose first and last stops share a
			// position has a zero period: CSS Images renders it as a
			// solid image of the gradient's average color (the stops
			// re-spaced equally), not as a split at that point.
			return averageStopColor(s)
		}
		if span > 0 {
			t = first + math.Mod(t-first, span)
			if t < first {
				t += span
			}
		}
	}
	if t <= s[0].Pos {
		return stopNRGBA(s[0].Color)
	}
	for i := 1; i < len(s); i++ {
		if t > s[i].Pos {
			continue
		}
		span := s[i].Pos - s[i-1].Pos
		if !(span > 0) {
			return stopNRGBA(s[i].Color)
		}
		f := (t - s[i-1].Pos) / span
		a, b := s[i-1].Color, s[i].Color
		lerp := func(p, q float64) float64 { return p + (q-p)*f }
		return stopNRGBA(css.Color{R: lerp(a.R, b.R), G: lerp(a.G, b.G), B: lerp(a.B, b.B), A: lerp(a.Alpha(), b.Alpha()), HasAlpha: true})
	}
	return stopNRGBA(s[len(s)-1].Color)
}

// averageStopColor returns the average color of the stops as CSS Images
// defines it for a gradient whose stops are re-spaced equally over an
// arbitrary non-zero length: each adjacent pair contributes its two
// premultiplied colors weighted by half the pair's share of the total
// length, so the end stops weigh 1/(2(n-1)) and the inner stops 1/(n-1).
func averageStopColor(s []GradientStopF) color.NRGBA {
	n := len(s)
	var pr, pg, pb, pa float64
	for i, st := range s {
		w := 1 / float64(n-1)
		if i == 0 || i == n-1 {
			w /= 2
		}
		a := st.Color.Alpha()
		pr += st.Color.R * a * w
		pg += st.Color.G * a * w
		pb += st.Color.B * a * w
		pa += a * w
	}
	if pa <= 0 {
		return color.NRGBA{}
	}
	return stopNRGBA(css.Color{R: pr / pa, G: pg / pa, B: pb / pa, A: pa, HasAlpha: true})
}

func stopNRGBA(c css.Color) color.NRGBA {
	u := func(v float64) uint8 {
		if math.IsNaN(v) {
			return 0
		}
		return uint8(math.Round(min(max(v, 0), 1) * 255))
	}
	return color.NRGBA{R: u(c.R), G: u(c.G), B: u(c.B), A: u(c.Alpha())}
}

// Bitmap renders the gradient area (GradW × GradH) as an image at pxPerPt
// pixels per point, with each side capped at maxDim pixels. Returns nil when
// the area is empty.
func (it GradientItem) Bitmap(pxPerPt float64, maxDim int) *image.NRGBA {
	if !(it.GradW > 0) || !(it.GradH > 0) || !(pxPerPt > 0) || maxDim < 1 {
		return nil
	}
	pw := min(max(int(math.Ceil(it.GradW*pxPerPt)), 1), maxDim)
	ph := min(max(int(math.Ceil(it.GradH*pxPerPt)), 1), maxDim)
	img := image.NewNRGBA(image.Rect(0, 0, pw, ph))
	for py := 0; py < ph; py++ {
		y := it.GradY + (float64(py)+0.5)*it.GradH/float64(ph)
		for px := 0; px < pw; px++ {
			x := it.GradX + (float64(px)+0.5)*it.GradW/float64(pw)
			c := it.ColorAt(it.Frac(x, y))
			i := img.PixOffset(px, py)
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
		}
	}
	return img
}
