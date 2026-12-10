package pdf

import (
	"bytes"
	"fmt"
	"math"
	"strings"
)

// Page is a single page; drawing methods append to its content stream.
type Page struct {
	w             *Writer
	width, height float64
	scale         float64 // multiplier for drawing coordinates; <=0 means 1
	buf           bytes.Buffer
	chunks        []*fontChunk // font chunks used, in first-use order
	chunkSet      map[*fontChunk]bool
	images        []*Image
	imageSet      map[*Image]bool
	objID         int
	contentID     int
	annots        []annotation
	patterns      []*bgPattern
	// fillAlpha and strokeAlpha are the current non-stroking (ca) and
	// stroking (CA) alphas. Both start at 1. gstates lists the ExtGState
	// resources this page has referenced, in first-use order.
	fillAlpha   float64
	strokeAlpha float64
	gsStack     []graphicsState
	gstates     []*extGState
	gsIndex     map[string]string
	// imageOpacity is the alpha DrawImage and DrawBackground paint with;
	// zero means unset (opaque). See SetImageOpacity.
	imageOpacity float64
	// forms are the transparency groups of this page (Issue #695), and
	// groupStack the groups being recorded; see BeginGroup.
	forms      []*formGroup
	groupStack []groupFrame
}

// formGroup is a transparency group Form XObject holding the content of
// one opacity group.
type formGroup struct {
	name  string
	data  []byte
	objID int
}

// groupFrame is the state saved by BeginGroup: the enclosing content and
// its graphics state.
type groupFrame struct {
	outer        []byte
	alpha        float64
	fill, stroke float64
	gsStack      []graphicsState
}

// BeginGroup starts an opacity group: the content drawn until the matching
// EndGroup is recorded into a transparency group XObject, which EndGroup
// paints with alpha a, so the group is composited as a whole. Groups nest.
func (p *Page) BeginGroup(a float64) {
	p.groupStack = append(p.groupStack, groupFrame{
		outer:   append([]byte(nil), p.buf.Bytes()...),
		alpha:   a,
		fill:    p.fillAlpha,
		stroke:  p.strokeAlpha,
		gsStack: p.gsStack,
	})
	p.buf.Reset()
	// The alpha constants are reset to 1 when a group XObject starts.
	p.fillAlpha, p.strokeAlpha = 1, 1
	p.gsStack = nil
}

// EndGroup ends the innermost group started by BeginGroup and paints it.
// Without an open group it does nothing.
func (p *Page) EndGroup() {
	n := len(p.groupStack)
	if n == 0 {
		return
	}
	f := p.groupStack[n-1]
	p.groupStack = p.groupStack[:n-1]
	// Close any q the group left open, so its content is balanced.
	for range p.gsStack {
		p.buf.WriteString("Q\n")
	}
	form := &formGroup{name: fmt.Sprintf("Fm%d", len(p.forms)), data: append([]byte(nil), p.buf.Bytes()...)}
	p.forms = append(p.forms, form)
	p.buf.Reset()
	p.buf.Write(f.outer)
	p.fillAlpha, p.strokeAlpha, p.gsStack = f.fill, f.stroke, f.gsStack
	a := min(max(f.alpha, 0), 1)
	fmt.Fprintf(&p.buf, "q\n/%s gs\n/%s gs\n/%s Do\nQ\n", p.extGState("ca", a), p.extGState("CA", a), form.name)
}

// SetImageOpacity sets the alpha (0..1) that following DrawImage and
// DrawBackground calls paint with, on top of the image's own alpha. Use
// 1 to return to opaque.
func (p *Page) SetImageOpacity(a float64) { p.imageOpacity = a }

// imageAlpha is the non-stroking alpha for painting an image.
func (p *Page) imageAlpha() float64 {
	if p.imageOpacity <= 0 || p.imageOpacity >= 1 {
		return 1
	}
	return p.imageOpacity
}

// graphicsState is the alpha pair saved by q and restored by Q.
type graphicsState struct {
	fill, stroke float64
}

// extGState is one ExtGState resource. op is "ca" or "CA".
type extGState struct {
	name  string
	op    string
	alpha float64
	objID int
}

// AddPage appends a page of the given size in points.
func (w *Writer) AddPage(width, height float64) *Page {
	p := &Page{
		w:           w,
		width:       width,
		height:      height,
		chunkSet:    make(map[*fontChunk]bool),
		imageSet:    make(map[*Image]bool),
		fillAlpha:   1,
		strokeAlpha: 1,
		gsIndex:     map[string]string{},
	}
	w.pages = append(w.pages, p)
	return p
}

// SetScale makes the drawing methods multiply coordinates, sizes, line widths,
// and font sizes by s. Values <= 0 or 1 leave them unchanged.
func (p *Page) SetScale(s float64) { p.scale = s }

// sc applies the page scale to v.
func (p *Page) sc(v float64) float64 {
	if p.scale <= 0 || p.scale == 1 {
		return v
	}
	return v * p.scale
}

// fy converts a top-left-origin y to PDF's bottom-left-origin y.
func (p *Page) fy(y float64) float64 { return p.height - y }

// SetFillColor sets an opaque fill color; components are 0..1.
func (p *Page) SetFillColor(r, g, b float64) { p.SetFillColorAlpha(r, g, b, 1) }

// SetFillColorAlpha sets the fill color and the non-stroking alpha (0..1).
// An alpha of 1 leaves the content stream unchanged from SetFillColor.
func (p *Page) SetFillColorAlpha(r, g, b, a float64) {
	p.setAlpha(false, a)
	fmt.Fprintf(&p.buf, "%s %s %s rg\n", num(r), num(g), num(b))
}

// SetStrokeColor sets an opaque stroke color; components are 0..1.
func (p *Page) SetStrokeColor(r, g, b float64) { p.SetStrokeColorAlpha(r, g, b, 1) }

// SetStrokeColorAlpha sets the stroke color and the stroking alpha (0..1).
// An alpha of 1 leaves the content stream unchanged from SetStrokeColor.
func (p *Page) SetStrokeColorAlpha(r, g, b, a float64) {
	p.setAlpha(true, a)
	fmt.Fprintf(&p.buf, "%s %s %s RG\n", num(r), num(g), num(b))
}

// setAlpha selects an ExtGState so the stroking or non-stroking alpha becomes
// a. The default alpha is 1, and an ExtGState is emitted only when the value
// actually changes, so a page that stays opaque never references one.
func (p *Page) setAlpha(stroking bool, a float64) {
	if math.IsNaN(a) || a < 0 {
		a = 0
	} else if a > 1 {
		a = 1
	}
	cur := &p.fillAlpha
	op := "ca"
	if stroking {
		cur = &p.strokeAlpha
		op = "CA"
	}
	if *cur == a {
		return
	}
	*cur = a
	fmt.Fprintf(&p.buf, "/%s gs\n", p.extGState(op, a))
}

func (p *Page) extGState(op string, a float64) string {
	key := op + " " + num(a)
	if name, ok := p.gsIndex[key]; ok {
		return name
	}
	gs := &extGState{name: fmt.Sprintf("GS%d", len(p.gstates)), op: op, alpha: a}
	p.gstates = append(p.gstates, gs)
	p.gsIndex[key] = gs.name
	return gs.name
}

func (p *Page) saveGS() {
	p.gsStack = append(p.gsStack, graphicsState{p.fillAlpha, p.strokeAlpha})
}

func (p *Page) restoreGS() {
	n := len(p.gsStack)
	if n == 0 {
		return
	}
	top := p.gsStack[n-1]
	p.gsStack = p.gsStack[:n-1]
	p.fillAlpha = top.fill
	p.strokeAlpha = top.stroke
}

func (p *Page) rect(x, y, w, h float64, op string) {
	x, y, w, h = p.sc(x), p.sc(y), p.sc(w), p.sc(h)
	fmt.Fprintf(&p.buf, "%s %s %s %s re %s\n", num(x), num(p.fy(y+h)), num(w), num(h), op)
}

// FillRect fills a rectangle whose top-left corner is (x, y).
func (p *Page) FillRect(x, y, w, h float64) { p.rect(x, y, w, h, "f") }

// StrokeRect strokes a rectangle outline.
func (p *Page) StrokeRect(x, y, w, h, lineWidth float64) {
	fmt.Fprintf(&p.buf, "%s w\n", num(p.sc(lineWidth)))
	p.rect(x, y, w, h, "S")
}

// FillStrokeRect fills and strokes a rectangle.
func (p *Page) FillStrokeRect(x, y, w, h, lineWidth float64) {
	fmt.Fprintf(&p.buf, "%s w\n", num(p.sc(lineWidth)))
	p.rect(x, y, w, h, "B")
}

// ClipRect saves the graphics state and restricts drawing to a rectangle whose
// top-left corner is (x, y). Call Restore to end the clip.
func (p *Page) ClipRect(x, y, w, h float64) {
	p.saveGS()
	x, y, w, h = p.sc(x), p.sc(y), p.sc(w), p.sc(h)
	fmt.Fprintf(&p.buf, "q\n%s %s %s %s re W n\n", num(x), num(p.fy(y+h)), num(w), num(h))
}

// ClipRoundedRect saves the graphics state and restricts drawing to a rounded
// rectangle. Radii use the same order and clamping as FillRoundedRect. Call
// Restore to end the clip.
func (p *Page) ClipRoundedRect(x, y, w, h float64, rx, ry [4]float64) {
	p.saveGS()
	p.buf.WriteString("q\n")
	p.roundedRect(x, y, w, h, rx, ry, "W n")
}

// Restore restores the graphics state saved by ClipRect or ClipRoundedRect.
func (p *Page) Restore() {
	p.buf.WriteString("Q\n")
	p.restoreGS()
}

// kappa is the cubic Bezier control-point factor that approximates a
// quarter circle.
const kappa = 0.5522847498

// roundedRect appends a closed rounded-rectangle path followed by op. Radii
// are ordered top-left, top-right, bottom-right, bottom-left and are clamped
// to half the width and height; a zero radius gives a square corner.
func (p *Page) roundedRect(x, y, w, h float64, rx, ry [4]float64, op string) {
	x, y, w, h = p.sc(x), p.sc(y), p.sc(w), p.sc(h)
	for i := 0; i < 4; i++ {
		rx[i] = min(max(p.sc(rx[i]), 0), w/2)
		ry[i] = min(max(p.sc(ry[i]), 0), h/2)
	}
	pt := func(px, py float64) string { return num(px) + " " + num(p.fy(py)) }
	curve := func(x1, y1, x2, y2, x3, y3 float64) {
		fmt.Fprintf(&p.buf, "%s %s %s c\n", pt(x1, y1), pt(x2, y2), pt(x3, y3))
	}
	r, b := x+w, y+h
	// Start after the top-left corner and walk clockwise (in top-left-origin
	// coordinates).
	fmt.Fprintf(&p.buf, "%s m\n", pt(x+rx[0], y))
	fmt.Fprintf(&p.buf, "%s l\n", pt(r-rx[1], y))
	if rx[1] > 0 && ry[1] > 0 {
		curve(r-rx[1]+rx[1]*kappa, y, r, y+ry[1]-ry[1]*kappa, r, y+ry[1])
	}
	fmt.Fprintf(&p.buf, "%s l\n", pt(r, b-ry[2]))
	if rx[2] > 0 && ry[2] > 0 {
		curve(r, b-ry[2]+ry[2]*kappa, r-rx[2]+rx[2]*kappa, b, r-rx[2], b)
	}
	fmt.Fprintf(&p.buf, "%s l\n", pt(x+rx[3], b))
	if rx[3] > 0 && ry[3] > 0 {
		curve(x+rx[3]-rx[3]*kappa, b, x, b-ry[3]+ry[3]*kappa, x, b-ry[3])
	}
	fmt.Fprintf(&p.buf, "%s l\n", pt(x, y+ry[0]))
	if rx[0] > 0 && ry[0] > 0 {
		curve(x, y+ry[0]-ry[0]*kappa, x+rx[0]-rx[0]*kappa, y, x+rx[0], y)
	}
	fmt.Fprintf(&p.buf, "h %s\n", op)
}

// FillRoundedRect fills a rectangle with elliptical corners; rx and ry are
// the corner radii (top-left, top-right, bottom-right, bottom-left).
func (p *Page) FillRoundedRect(x, y, w, h float64, rx, ry [4]float64) {
	p.roundedRect(x, y, w, h, rx, ry, "f")
}

// StrokeRoundedRect strokes a rounded rectangle outline.
func (p *Page) StrokeRoundedRect(x, y, w, h, lineWidth float64, rx, ry [4]float64) {
	fmt.Fprintf(&p.buf, "%s w\n", num(p.sc(lineWidth)))
	p.roundedRect(x, y, w, h, rx, ry, "S")
}

// FillStrokeRoundedRect fills and strokes a rounded rectangle.
func (p *Page) FillStrokeRoundedRect(x, y, w, h, lineWidth float64, rx, ry [4]float64) {
	fmt.Fprintf(&p.buf, "%s w\n", num(p.sc(lineWidth)))
	p.roundedRect(x, y, w, h, rx, ry, "B")
}

// DrawLine strokes a line segment.
func (p *Page) DrawLine(x1, y1, x2, y2, lineWidth float64) {
	x1, y1, x2, y2, lineWidth = p.sc(x1), p.sc(y1), p.sc(x2), p.sc(y2), p.sc(lineWidth)
	fmt.Fprintf(&p.buf, "%s w\n%s %s m %s %s l S\n",
		num(lineWidth), num(x1), num(p.fy(y1)), num(x2), num(p.fy(y2)))
}

// DrawStyledLine strokes a line segment in the given style: "dashed" (dashes
// of 3 line widths with 2 line width gaps), "dotted" (round dots spaced 2 line
// widths apart), or anything else for a solid line. The dash and cap settings
// are scoped to the line with q/Q.
func (p *Page) DrawStyledLine(x1, y1, x2, y2, lineWidth float64, style string) {
	lw := p.sc(lineWidth)
	var setup string
	switch style {
	case "dashed":
		setup = fmt.Sprintf("[%s %s] 0 d\n", num(3*lw), num(2*lw))
	case "dotted":
		setup = fmt.Sprintf("1 J\n[0 %s] 0 d\n", num(2*lw))
	default:
		p.DrawLine(x1, y1, x2, y2, lineWidth)
		return
	}
	p.buf.WriteString("q\n" + setup)
	p.DrawLine(x1, y1, x2, y2, lineWidth)
	p.buf.WriteString("Q\n")
}

// ShowText draws s with its baseline origin at (x, y) in the current fill color.
func (p *Page) ShowText(f *Font, size, x, y float64, s string) {
	size, x, y = p.sc(size), p.sc(x), p.sc(y)
	type run struct {
		chunk *fontChunk
		codes []byte
	}
	var runs []run
	for _, r := range s {
		if r < 0x20 {
			continue
		}
		c, code := f.code(r)
		if len(runs) == 0 || runs[len(runs)-1].chunk != c {
			runs = append(runs, run{chunk: c})
		}
		last := &runs[len(runs)-1]
		last.codes = append(last.codes, code)
	}
	if len(runs) == 0 {
		return
	}
	fmt.Fprintf(&p.buf, "BT\n1 0 0 1 %s %s Tm\n", num(x), num(p.fy(y)))
	for _, r := range runs {
		if !p.chunkSet[r.chunk] {
			p.chunkSet[r.chunk] = true
			p.chunks = append(p.chunks, r.chunk)
		}
		// The text position advances after each Tj, so chunk switches stay aligned.
		fmt.Fprintf(&p.buf, "/%s %s Tf\n<%X> Tj\n", r.chunk.name, num(size), r.codes)
	}
	p.buf.WriteString("ET\n")
}

// DrawImage draws img into the rectangle with top-left corner (x, y).
// An image paints with its own alpha (its SMask, if any), so a fill alpha
// selected for an earlier element must not leak into it; only the opacity
// from SetImageOpacity applies.
func (p *Page) DrawImage(img *Image, x, y, w, h float64) {
	p.setAlpha(false, p.imageAlpha())
	if !p.imageSet[img] {
		p.imageSet[img] = true
		p.images = append(p.images, img)
	}
	x, y, w, h = p.sc(x), p.sc(y), p.sc(w), p.sc(h)
	fmt.Fprintf(&p.buf, "q %s 0 0 %s %s %s cm /%s Do Q\n",
		num(w), num(h), num(x), num(p.fy(y+h)), img.name())
}

// bgPattern is a colored tiling pattern used to paint a repeating background.
type bgPattern struct {
	img          *Image
	tileW, tileH float64
	stepX, stepY float64
	tx, ty       float64
	name         string
	objID        int
}

// DrawBackground paints img clipped to the border box (x, y, w, h). One tile
// of size tileW × tileH has its top-left at (originX, originY) in the same
// top-left coordinate space. repX and repY repeat the tile from that point.
// Radii match FillRoundedRect; all zero is a rectangular clip.
func (p *Page) DrawBackground(img *Image, x, y, w, h float64, rx, ry [4]float64, originX, originY, tileW, tileH float64, repX, repY bool) {
	if img == nil || !(w > 0) || !(h > 0) || !(tileW > 0) || !(tileH > 0) {
		return
	}
	rounded := rx != [4]float64{} || ry != [4]float64{}
	if !repX && !repY {
		if rounded {
			p.ClipRoundedRect(x, y, w, h, rx, ry)
		} else {
			p.ClipRect(x, y, w, h)
		}
		p.DrawImage(img, originX, originY, tileW, tileH)
		p.Restore()
		return
	}
	tw, th := p.sc(tileW), p.sc(tileH)
	if !(tw > 0) || !(th > 0) {
		return
	}
	// A non-repeating axis uses a step large enough that only the phase at
	// the origin intersects the page.
	stepX, stepY := tw, th
	span := p.width + p.height + tw + th
	if !repX {
		stepX = span
	}
	if !repY {
		stepY = span
	}
	pat := &bgPattern{
		img:   img,
		tileW: tw, tileH: th,
		stepX: stepX, stepY: stepY,
		tx:   p.sc(originX),
		ty:   p.fy(p.sc(originY + tileH)),
		name: fmt.Sprintf("P%d", len(p.patterns)),
	}
	p.patterns = append(p.patterns, pat)
	// The pattern's tiles are images: like DrawImage, they paint with
	// their own alpha, not with a fill alpha left over from the
	// background color or an earlier element.
	p.setAlpha(false, p.imageAlpha())
	p.buf.WriteString("q\n")
	fmt.Fprintf(&p.buf, "/Pattern cs /%s scn\n", pat.name)
	if rounded {
		p.roundedRect(x, y, w, h, rx, ry, "f")
	} else {
		p.rect(x, y, w, h, "f")
	}
	p.buf.WriteString("Q\n")
}

func (w *Writer) writePage(p *Page) {
	for len(p.groupStack) > 0 {
		p.EndGroup()
	}
	w.stream(p.contentID, "", p.buf.Bytes(), true)
	var res strings.Builder
	res.WriteString("<<")
	if len(p.chunks) > 0 {
		res.WriteString(" /Font <<")
		for _, c := range p.chunks {
			fmt.Fprintf(&res, " /%s %d 0 R", c.name, c.objID)
		}
		res.WriteString(" >>")
	}
	if len(p.images) > 0 || len(p.forms) > 0 {
		res.WriteString(" /XObject <<")
		for _, im := range p.images {
			fmt.Fprintf(&res, " /%s %d 0 R", im.name(), im.objID)
		}
		for _, f := range p.forms {
			fmt.Fprintf(&res, " /%s %d 0 R", f.name, f.objID)
		}
		res.WriteString(" >>")
	}
	if len(p.patterns) > 0 {
		res.WriteString(" /Pattern <<")
		for _, pat := range p.patterns {
			fmt.Fprintf(&res, " /%s %d 0 R", pat.name, pat.objID)
		}
		res.WriteString(" >>")
	}
	if len(p.gstates) > 0 {
		res.WriteString(" /ExtGState <<")
		for _, gs := range p.gstates {
			fmt.Fprintf(&res, " /%s %d 0 R", gs.name, gs.objID)
		}
		res.WriteString(" >>")
	}
	res.WriteString(" >>")
	// The groups share the page's resources; their content uses the
	// page's coordinate system.
	for _, f := range p.forms {
		w.stream(f.objID, fmt.Sprintf("/Type /XObject /Subtype /Form /BBox [0 0 %s %s] /Group << /S /Transparency >> /Resources %s",
			num(p.width), num(p.height), res.String()), f.data, true)
	}
	extra := ""
	if len(p.annots) > 0 {
		var b strings.Builder
		b.WriteString(" /Annots [")
		for _, a := range p.annots {
			fmt.Fprintf(&b, " %d 0 R", a.id)
		}
		b.WriteString(" ]")
		extra = b.String()
	}
	w.obj(p.objID, fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %s %s] /Resources %s /Contents %d 0 R%s >>",
		w.pagesID, num(p.width), num(p.height), res.String(), p.contentID, extra))
}
