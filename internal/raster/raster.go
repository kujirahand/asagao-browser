// Package raster draws laid-out pages into bitmaps. It is the PNG
// counterpart of package render, which draws the same items through the pdf
// package.
package raster

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/datauri"
	"github.com/kujirahand/asagao-browser/internal/filex"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/loadprofile"
	"github.com/kujirahand/asagao-browser/internal/svgimg"
	"github.com/kujirahand/asagao-browser/internal/text"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// Image dimension limits; larger images are skipped. Keep in sync with
// internal/layout and internal/render.
const (
	maxImageDim    = 8192
	maxImagePixels = 33000000
)

// maxImageFileSize caps the size of an image file.
const maxImageFileSize = 64 << 20

// maxTotalImagePixels bounds the decoded pixels of all images in one
// conversion: each image is retained until the last page is drawn.
const maxTotalImagePixels = 100_000_000

// Bitmap limits: a page may be at most maxPageSide pixels on a side and
// maxPagePixels in area, and all pages together maxTotalPixels, so an
// oversized scale fails instead of exhausting memory.
const (
	maxPageSide    = 32768
	maxPagePixels  = 50_000_000
	maxTotalPixels = 200_000_000
)

// maxClipPixels bounds the total pixels of the clip layers alive at one
// time. Nested clips and opacity groups can each retain overlapping
// regions. It is a variable so tests can shrink it.
var maxClipPixels = 100_000_000

// maxDashes bounds the dashes or dots of one line; a longer pattern is
// drawn solid.
const maxDashes = 50000

// defaultScale is used when the scale argument is not positive.
const defaultScale = 2

type point struct{ x, y float64 }

type faceKey struct {
	face *text.Face
	size float64
}

// clipLayer remembers the target below a clip and the clip rectangle in
// pixels.
type clipLayer struct {
	below *image.NRGBA
	rect  image.Rectangle
	// alpha, when below 1, composites the layer as an opacity group
	// (Issue #695).
	alpha float64
}

type renderer struct {
	fonts *text.FontSet
	// rootDir confines image files to the outermost document's directory
	// tree; see filex.ReadUnder.
	rootDir string
	// allowExternal lets image files lie outside rootDir.
	allowExternal bool
	// scale is the number of pixels per point.
	scale float64
	// pageScale is the layout page's own scale; k = scale*pageScale
	// converts item coordinates to pixels.
	pageScale float64
	k         float64

	// dst is the current drawing target: the page image, or the topmost
	// clip layer.
	dst   *image.NRGBA
	stack []clipLayer
	// clipPixels is the total size of the live clip layers, charged
	// against maxClipPixels; err records the first fatal draw error.
	clipPixels int
	err        error

	ras   vector.Rasterizer
	faces map[faceKey]font.Face

	// cache holds the decoded images shared by every page of one
	// conversion; it is nil for a renderer used outside RenderEach.
	cache *imageCache
}

// imageCache is the decoded-image store shared by the page renderers of
// one conversion. Decoding and the total-pixel budget are serialized by
// mu: each distinct image is decoded at most once per conversion, as
// before, while the drawing itself proceeds in parallel. One softening
// versus the sequential version: the budget is charged in decode order,
// so when a conversion exceeds the budget, which images are skipped as
// unusable (a load error never fails a conversion; see renderer.image)
// can depend on scheduling rather than page order.
type imageCache struct {
	mu          sync.Mutex
	images      map[string]image.Image
	failed      map[string]error
	totalPixels int
}

func newImageCache() *imageCache {
	return &imageCache{
		images: map[string]image.Image{},
		failed: map[string]error{},
	}
}

// BandHeight returns the largest page height in points whose bitmap
// at the given scale and page width stays within the per-page bitmap
// limits, or zero when the width alone already exceeds them. Callers
// that lay out continuous pages for PNG output use it as the layout
// band height (layout.Options.MaxPageHeight), so a page of any length
// renders as a stack of in-limit bands (Issue #356).
func BandHeight(widthPt, scale float64) float64 {
	if scale <= 0 {
		scale = defaultScale
	}
	w := math.Round(widthPt * scale)
	if w < 1 || w > maxPageSide {
		return 0
	}
	h := float64(maxPageSide)
	if byArea := float64(maxPagePixels) / w; byArea < h {
		h = byArea
	}
	// Stay one pixel under the limit: RenderEach rounds the height
	// back up to whole pixels.
	h = math.Floor(h) - 1
	if h < 1 {
		return 0
	}
	return h / scale
}

// Render draws pages into bitmaps, one per page, sized Width x Height points
// times scale pixels (scale <= 0 means 2, i.e. 144 dpi). Image files are
// resolved against the directory each ImageItem names and confined to
// rootDir unless allowExternal is set, like package render.
func Render(pages []*layout.Page, fonts *text.FontSet, rootDir string, allowExternal bool, scale float64) ([]*image.NRGBA, error) {
	var out []*image.NRGBA
	err := RenderEach(pages, fonts, rootDir, allowExternal, scale, func(img *image.NRGBA) error {
		out = append(out, img)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// maxRenderWorkers bounds the pages drawn concurrently by RenderEach.
const maxRenderWorkers = 8

// RenderEach is Render delivering each page's bitmap to fn before the
// next page is drawn, so a caller that encodes or writes pages as they
// arrive does not hold every raw bitmap at once. Pages are drawn
// concurrently (up to maxRenderWorkers at a time, with a bounded number
// of bitmaps in flight) but delivered to fn strictly in page order; the
// first error in page order — a draw error or one returned by fn —
// stops the conversion. The size limits and the total bitmap budget are
// all checked before any page is drawn.
func RenderEach(pages []*layout.Page, fonts *text.FontSet, rootDir string, allowExternal bool, scale float64, fn func(*image.NRGBA) error) error {
	if scale <= 0 {
		scale = defaultScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) {
		return fmt.Errorf("raster: invalid scale %v", scale)
	}
	total := 0
	for _, p := range pages {
		w, h := math.Round(p.Width*scale), math.Round(p.Height*scale)
		if !(w >= 1 && h >= 1) || w > maxPageSide || h > maxPageSide || w*h > maxPagePixels {
			return fmt.Errorf("raster: page of %vx%v points at scale %v is out of range", p.Width, p.Height, scale)
		}
		total += int(w) * int(h)
		if total > maxTotalPixels {
			return errors.New("raster: the pages exceed the total bitmap budget")
		}
	}
	cache := newImageCache()
	workers := min(runtime.GOMAXPROCS(0), len(pages), maxRenderWorkers)
	if workers <= 1 {
		for _, p := range pages {
			img, err := renderPage(p, fonts, rootDir, allowExternal, scale, cache)
			if err != nil {
				return err
			}
			if err := fn(img); err != nil {
				return err
			}
		}
		return nil
	}
	type renderResult struct {
		img *image.NRGBA
		err error
	}
	results := make([]chan renderResult, len(pages))
	for i := range results {
		results[i] = make(chan renderResult, 1)
	}
	done := make(chan struct{})
	// sem bounds the bitmaps rendered ahead of delivery: the dispatcher
	// takes a slot for each page, in page order, before handing the page to
	// a worker, and the deliverer returns the slot after fn has consumed
	// that page. Slots are thus taken in the same order the pages are
	// delivered, so the page the deliverer waits for always already holds
	// a slot and no circular wait can arise; at most cap(sem) bitmaps
	// exist at once.
	sem := make(chan struct{}, workers*2)
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				img, err := renderPage(pages[idx], fonts, rootDir, allowExternal, scale, cache)
				results[idx] <- renderResult{img, err}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for i := range pages {
			select {
			case sem <- struct{}{}:
			case <-done:
				return
			}
			select {
			case jobs <- i:
			case <-done:
				// The slot taken for page i is never returned by the
				// deliverer, but done is closed only when the whole
				// conversion is ending, so nothing waits on it.
				return
			}
		}
	}()
	var retErr error
	for i := range pages {
		res := <-results[i]
		if res.err != nil {
			retErr = res.err
			break
		}
		if err := fn(res.img); err != nil {
			retErr = err
			break
		}
		<-sem
	}
	close(done)
	wg.Wait()
	return retErr
}

// renderPage draws one page into a fresh bitmap. Each page gets its own
// renderer (and font faces); only the decoded-image cache is shared.
func renderPage(p *layout.Page, fonts *text.FontSet, rootDir string, allowExternal bool, scale float64, cache *imageCache) (*image.NRGBA, error) {
	r := &renderer{
		fonts:         fonts,
		rootDir:       rootDir,
		allowExternal: allowExternal,
		scale:         scale,
		faces:         map[faceKey]font.Face{},
		cache:         cache,
	}
	defer func() {
		for _, f := range r.faces {
			if f != nil {
				f.Close()
			}
		}
	}()
	w, h := math.Round(p.Width*scale), math.Round(p.Height*scale)
	page := image.NewNRGBA(image.Rect(0, 0, int(w), int(h)))
	draw.Draw(page, page.Bounds(), image.White, image.Point{}, draw.Src)
	r.pageScale = p.Scale
	if r.pageScale <= 0 {
		r.pageScale = 1
	}
	r.k = scale * r.pageScale
	r.dst = page
	for _, it := range p.Items {
		if r.err != nil {
			break
		}
		r.item(it)
	}
	// Close clips the page left open.
	for len(r.stack) > 0 {
		r.popClip()
	}
	if r.err != nil {
		return nil, r.err
	}
	return page, nil
}

func (r *renderer) item(it layout.Item) {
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
	case layout.ClipItem:
		if it.End {
			r.popClip()
		} else {
			r.pushClip(it)
		}
	}
}

// toColor converts a CSS color (components 0..1) to a pixel color.
// A color with no alpha is opaque.
func toColor(c css.Color) color.NRGBA {
	u := func(v float64) uint8 {
		if math.IsNaN(v) {
			return 0
		}
		return uint8(math.Round(min(max(v, 0), 1) * 255))
	}
	return color.NRGBA{R: u(c.R), G: u(c.G), B: u(c.B), A: u(c.Alpha())}
}

func (r *renderer) pushClip(it layout.ClipItem) {
	x0, y0 := sane(it.X*r.k), sane(it.Y*r.k)
	x1, y1 := sane((it.X+it.W)*r.k), sane((it.Y+it.H)*r.k)
	rect := image.Rect(int(math.Floor(x0)), int(math.Floor(y0)), int(math.Ceil(x1)), int(math.Ceil(y1))).
		Intersect(r.dst.Bounds())
	layer := rect.Dx() * rect.Dy()
	if r.clipPixels+layer > maxClipPixels {
		r.err = errors.New("raster: nested clips exceed the layer pixel budget")
		return
	}
	r.clipPixels += layer
	alpha, _ := it.Group()
	r.stack = append(r.stack, clipLayer{below: r.dst, rect: rect, alpha: alpha})
	r.dst = image.NewNRGBA(rect)
}

func (r *renderer) popClip() {
	if len(r.stack) == 0 {
		return
	}
	top := r.stack[len(r.stack)-1]
	r.stack = r.stack[:len(r.stack)-1]
	r.clipPixels -= top.rect.Dx() * top.rect.Dy()
	if !top.rect.Empty() {
		compositeClip(top.below, top.rect, r.dst, top.alpha)
	}
	r.dst = top.below
}

// compositeClip draws src over dst within rect, scaled by the group alpha.
// Layers are mostly transparent, so fully transparent source pixels are
// skipped and opaque ones are copied. Other image types fall back to
// draw.Draw / draw.DrawMask.
func compositeClip(dst draw.Image, rect image.Rectangle, src image.Image, alpha float64) {
	d, ok1 := dst.(*image.NRGBA)
	s, ok2 := src.(*image.NRGBA)
	// The fast loop below covers the common opaque-group case. Group
	// alpha (opacity) goes through DrawMask: its 16-bit premultiplied
	// math rounds differently enough at low alphas that an 8-bit
	// approximation drifts by more than the tolerated 2 levels.
	if !ok1 || !ok2 || alpha < 1 {
		if alpha < 1 {
			mask := image.NewUniform(color.Alpha{A: uint8(math.Round(alpha * 255))})
			draw.DrawMask(dst, rect, src, rect.Min, mask, image.Point{}, draw.Over)
		} else {
			draw.Draw(dst, rect, src, rect.Min, draw.Over)
		}
		return
	}
	rect = rect.Intersect(d.Bounds()).Intersect(s.Bounds())
	if rect.Empty() {
		return
	}
	w := rect.Dx()
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		sp := s.Pix[s.PixOffset(rect.Min.X, y):]
		dp := d.Pix[d.PixOffset(rect.Min.X, y):]
		for i := 0; i < w*4; i += 4 {
			sa := int(sp[i+3])
			if sa == 0 {
				// draw.Draw round-trips through premultiplied color,
				// which normalizes a fully transparent pixel's RGB
				// to zero; match that so output stays identical.
				if dp[i+3] == 0 {
					dp[i], dp[i+1], dp[i+2] = 0, 0, 0
				}
				continue
			}
			if sa == 255 {
				copy(dp[i:i+4], sp[i:i+4])
				continue
			}
			ea := sa
			da := int(dp[i+3])
			den := ea*255 + da*(255-ea)
			if den == 0 {
				dp[i], dp[i+1], dp[i+2], dp[i+3] = 0, 0, 0, 0
				continue
			}
			half := den / 2
			for c := 0; c < 3; c++ {
				num := int(sp[i+c])*ea*255 + int(dp[i+c])*da*(255-ea)
				dp[i+c] = uint8((num + half) / den)
			}
			dp[i+3] = uint8((den + 127) / 255)
		}
	}
}

// rasterFace returns the cached font.Face for face at size points (before
// the render scale), or nil if it cannot be created.
func (r *renderer) rasterFace(face *text.Face, size float64) font.Face {
	key := faceKey{face, size}
	f, ok := r.faces[key]
	if !ok {
		var err error
		if f, err = face.RasterFace(size, r.scale); err != nil {
			f = nil
		}
		r.faces[key] = f
	}
	return f
}

func (r *renderer) text(it layout.TextItem) {
	face := it.Face
	if face == nil && r.fonts != nil {
		face = r.fonts.BaseFace(it.Bold, it.Italic)
	}
	if face == nil || !(it.Size > 0) {
		return
	}
	col := toColor(it.Color)
	if rf := r.rasterFace(face, it.Size*r.pageScale); rf != nil {
		// Draw rune by rune and advance by the layout's own advances, so
		// the glyphs sit exactly where layout measured them.
		d := font.Drawer{Dst: r.dst, Src: image.NewUniform(col), Face: rf}
		x, y := sane(it.X*r.k), sane(it.Y*r.k)
		for _, ch := range it.Text {
			if ch < 0x20 {
				continue
			}
			if text.IsEmojiJoiner(ch) {
				continue
			}
			if em := r.emojiFor(face, ch); em != nil {
				r.emoji(em.Glyph(ch), x, y, it.Size*r.k)
				x += em.Advance(ch, it.Size) * r.k
				continue
			}
			d.Dot = fixed.Point26_6{X: fixed.Int26_6(math.Round(x * 64)), Y: fixed.Int26_6(math.Round(y * 64))}
			d.DrawString(string(ch))
			x += face.Advance(ch, it.Size) * r.k
		}
	}
	if it.Underline {
		width := face.Measure(it.Text, it.Size)
		thickness := max(it.Size/18, 0.5)
		y := it.Y + it.Size*0.12
		r.line(layout.LineItem{X1: it.X, Y1: y, X2: it.X + width, Y2: y, LineWidth: thickness, Color: it.Color})
	}
	if it.LineThrough {
		width := face.Measure(it.Text, it.Size)
		thickness := max(it.Size/18, 0.5)
		y := it.Y - it.Size*0.35
		r.line(layout.LineItem{X1: it.X, Y1: y, X2: it.X + width, Y2: y, LineWidth: thickness, Color: it.Color})
	}
}

// emoji draws a color emoji bitmap with its pen position at device
// coordinates (x, baseline) for text of the given size in device pixels.
func (r *renderer) emoji(g *text.EmojiGlyph, x, baseline, size float64) {
	if g == nil || g.PPEM <= 0 {
		return
	}
	bd := g.Image.Bounds()
	iw, ih := bd.Dx(), bd.Dy()
	if iw == 0 || ih == 0 {
		return
	}
	sc := size / g.PPEM
	left := x + g.OriginX*sc
	top := baseline - (g.OriginY+float64(ih))*sc
	dr := image.Rect(int(math.Round(left)), int(math.Round(top)),
		int(math.Round(left+float64(iw)*sc)), int(math.Round(top+float64(ih)*sc)))
	if dr.Empty() || dr.Intersect(r.dst.Bounds()).Empty() {
		return
	}
	draw.CatmullRom.Scale(r.dst, dr, g.Image, bd, draw.Over, nil)
}

// emojiFor returns the emoji font that stands in for ch, or nil.
func (r *renderer) emojiFor(face *text.Face, ch rune) *text.EmojiFont {
	if r.fonts == nil {
		return nil
	}
	return r.fonts.EmojiFor(face, ch)
}

// sane maps NaN to 0 and clamps v so it converts to int safely.
func sane(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	return min(max(v, -1e7), 1e7)
}

// fill fills the union of the polygons (pixel coordinates) in col. Polygons
// wound opposite to the others cut holes.
func (r *renderer) fill(col color.NRGBA, polys ...[]point) {
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, poly := range polys {
		for i := range poly {
			p := point{sane(poly[i].x), sane(poly[i].y)}
			poly[i] = p
			minX, maxX = min(minX, p.x), max(maxX, p.x)
			minY, maxY = min(minY, p.y), max(maxY, p.y)
		}
	}
	box := image.Rect(int(math.Floor(minX)), int(math.Floor(minY)), int(math.Ceil(maxX)), int(math.Ceil(maxY))).
		Intersect(r.dst.Bounds())
	if box.Empty() {
		return
	}
	r.ras.Reset(box.Dx(), box.Dy())
	for _, poly := range polys {
		for i, p := range poly {
			x, y := float32(p.x-float64(box.Min.X)), float32(p.y-float64(box.Min.Y))
			if i == 0 {
				r.ras.MoveTo(x, y)
			} else {
				r.ras.LineTo(x, y)
			}
		}
		if len(poly) > 0 {
			r.ras.ClosePath()
		}
	}
	r.ras.Draw(r.dst, box, image.NewUniform(col), image.Point{})
}

// roundedPoly returns the outline of a rectangle with elliptical corners as
// a clockwise polygon (y down). Radii are ordered top-left, top-right,
// bottom-right, bottom-left; a corner whose radius is zero in either
// direction is square.
func roundedPoly(x, y, w, h float64, rx, ry [4]float64) []point {
	r, b := x+w, y+h
	centers := [4]point{{x + rx[0], y + ry[0]}, {r - rx[1], y + ry[1]}, {r - rx[2], b - ry[2]}, {x + rx[3], b - ry[3]}}
	corners := [4]point{{x, y}, {r, y}, {r, b}, {x, b}}
	var poly []point
	for i := 0; i < 4; i++ {
		if !(rx[i] > 0 && ry[i] > 0) {
			poly = append(poly, corners[i])
			continue
		}
		steps := min(4+int(math.Ceil(0.8*max(rx[i], ry[i]))), 64)
		for s := 0; s <= steps; s++ {
			a := (float64(i+2) + float64(s)/float64(steps)) * math.Pi / 2
			poly = append(poly, point{centers[i].x + rx[i]*math.Cos(a), centers[i].y + ry[i]*math.Sin(a)})
		}
	}
	return poly
}

func reversed(poly []point) []point {
	out := make([]point, len(poly))
	for i, p := range poly {
		out[len(poly)-1-i] = p
	}
	return out
}

// rectFill fills the axis-aligned rectangle [x, right) x [y, bottom) in col
// without the vector rasterizer. Fully covered pixels are drawn in one bulk
// draw; the partially covered edge pixels are blended by their coverage.
func (r *renderer) rectFill(col color.NRGBA, x, y, right, bottom float64) {
	if col.A == 0 {
		return
	}
	bbox := image.Rect(int(math.Floor(x)), int(math.Floor(y)), int(math.Ceil(right)), int(math.Ceil(bottom))).
		Intersect(r.dst.Bounds())
	if bbox.Empty() {
		return
	}
	interior := image.Rect(int(math.Ceil(x)), int(math.Ceil(y)), int(math.Floor(right)), int(math.Floor(bottom))).
		Intersect(bbox)
	if !interior.Empty() {
		op := draw.Over
		if col.A == 255 {
			op = draw.Src
		}
		draw.Draw(r.dst, interior, image.NewUniform(col), image.Point{}, op)
	}
	// overlap returns how much of pixel [p, p+1) lies in [lo, hi).
	overlap := func(p int, lo, hi float64) float64 {
		return max(0, min(float64(p+1), hi)-max(float64(p), lo))
	}
	edge := func(px, py int) {
		cov := overlap(px, x, right) * overlap(py, y, bottom)
		if cov <= 0 {
			return
		}
		sa := float64(col.A) * cov // effective source alpha, 0..255
		i := r.dst.PixOffset(px, py)
		pix := r.dst.Pix[i : i+4 : i+4]
		da := float64(pix[3])
		oa := sa + da*(1-sa/255)
		if oa <= 0 {
			return
		}
		// Straight-alpha source-over.
		mix := func(s, d uint8) uint8 {
			v := (float64(s)*sa + float64(d)*da*(1-sa/255)) / oa
			return uint8(min(max(v+0.5, 0), 255))
		}
		pix[0], pix[1], pix[2] = mix(col.R, pix[0]), mix(col.G, pix[1]), mix(col.B, pix[2])
		pix[3] = uint8(min(oa+0.5, 255))
	}
	if interior.Empty() {
		for py := bbox.Min.Y; py < bbox.Max.Y; py++ {
			for px := bbox.Min.X; px < bbox.Max.X; px++ {
				edge(px, py)
			}
		}
		return
	}
	for py := bbox.Min.Y; py < interior.Min.Y; py++ {
		for px := bbox.Min.X; px < bbox.Max.X; px++ {
			edge(px, py)
		}
	}
	for py := interior.Max.Y; py < bbox.Max.Y; py++ {
		for px := bbox.Min.X; px < bbox.Max.X; px++ {
			edge(px, py)
		}
	}
	for py := interior.Min.Y; py < interior.Max.Y; py++ {
		for px := bbox.Min.X; px < interior.Min.X; px++ {
			edge(px, py)
		}
		for px := interior.Max.X; px < bbox.Max.X; px++ {
			edge(px, py)
		}
	}
}

func (r *renderer) rect(it layout.RectItem) {
	x, y, w, h := sane(it.X*r.k), sane(it.Y*r.k), sane(it.W*r.k), sane(it.H*r.k)
	var rx, ry [4]float64
	if it.RadiusX != [4]float64{} && it.RadiusY != [4]float64{} {
		for i := range rx {
			rx[i] = min(max(sane(it.RadiusX[i]*r.k), 0), w/2)
			ry[i] = min(max(sane(it.RadiusY[i]*r.k), 0), h/2)
			if !(rx[i] > 0 && ry[i] > 0) {
				rx[i], ry[i] = 0, 0
			}
		}
	}
	if it.Fill != nil && w > 0 && h > 0 {
		col := toColor(*it.Fill)
		right, bottom := x+w, y+h
		if rx == [4]float64{} && ry == [4]float64{} {
			r.rectFill(col, x, y, sane(right), sane(bottom))
		} else {
			r.fill(col, roundedPoly(x, y, w, h, rx, ry))
		}
	}
	if it.Stroke == nil {
		return
	}
	lw := sane(it.LineWidth * r.k)
	if lw <= 0 {
		lw = 1 // a hairline is one device pixel wide
	}
	// The stroke is centered on the outline: a ring between the outline
	// grown by half the width and the outline shrunk by it.
	d := lw / 2
	var orx, ory, irx, iry [4]float64
	for i := range rx {
		if rx[i] > 0 {
			orx[i], ory[i] = rx[i]+d, ry[i]+d
		}
		if rx[i] > d && ry[i] > d {
			irx[i], iry[i] = rx[i]-d, ry[i]-d
		}
	}
	outer := roundedPoly(x-d, y-d, w+lw, h+lw, orx, ory)
	if w-lw > 0 && h-lw > 0 {
		inner := reversed(roundedPoly(x+d, y+d, w-lw, h-lw, irx, iry))
		r.fill(toColor(*it.Stroke), outer, inner)
	} else {
		r.fill(toColor(*it.Stroke), outer)
	}
}

// line strokes a straight line like pdf.Page.DrawStyledLine: dashes are 3
// line widths long with 2 line width gaps, dots are round and spaced 2 line
// widths apart.
func (r *renderer) line(it layout.LineItem) {
	x1, y1, x2, y2 := sane(it.X1*r.k), sane(it.Y1*r.k), sane(it.X2*r.k), sane(it.Y2*r.k)
	lw := sane(it.LineWidth * r.k)
	if lw <= 0 {
		lw = 1
	}
	length := math.Hypot(x2-x1, y2-y1)
	if length == 0 {
		return
	}
	ux, uy := (x2-x1)/length, (y2-y1)/length
	hw := lw / 2
	// span returns the butt-capped quad covering [a, b] along the line.
	span := func(a, b float64) []point {
		ax, ay := x1+ux*a, y1+uy*a
		bx, by := x1+ux*b, y1+uy*b
		return []point{
			{ax - uy*hw, ay + ux*hw}, {bx - uy*hw, by + ux*hw},
			{bx + uy*hw, by - ux*hw}, {ax + uy*hw, ay - ux*hw},
		}
	}
	var polys [][]point
	switch {
	case it.Style == "dashed" && length/(5*lw) < maxDashes:
		for t := 0.0; t < length; t += 5 * lw {
			polys = append(polys, span(t, min(t+3*lw, length)))
		}
	case it.Style == "dotted" && length/(2*lw) < maxDashes:
		var round [4]float64
		for i := range round {
			round[i] = hw
		}
		for t := 0.0; t <= length; t += 2 * lw {
			polys = append(polys, roundedPoly(x1+ux*t-hw, y1+uy*t-hw, lw, lw, round, round))
		}
	default:
		polys = [][]point{span(0, length)}
	}
	r.fill(toColor(it.Color), polys...)
}

// background paints a CSS background image over the pixels already in the
// clip, so it sits on top of a background color drawn earlier. A rounded
// border box clips the image the same way the color fill is shaped.
func (r *renderer) background(it layout.BackgroundImageItem) {
	if !(it.W > 0) || !(it.H > 0) || !(it.TileW > 0) || !(it.TileH > 0) || !(r.k > 0) {
		return
	}
	img, err := r.loadImage(it.Src, it.Dir)
	if err != nil {
		return
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return
	}
	x0 := int(math.Floor(sane(it.X * r.k)))
	y0 := int(math.Floor(sane(it.Y * r.k)))
	x1 := int(math.Ceil(sane((it.X + it.W) * r.k)))
	y1 := int(math.Ceil(sane((it.Y + it.H) * r.k)))
	rect := image.Rect(x0, y0, x1, y1).Intersect(r.dst.Bounds())
	if rect.Empty() {
		return
	}
	rounded := it.RadiusX != [4]float64{} || it.RadiusY != [4]float64{}
	opacity := it.Alpha()
	for py := rect.Min.Y; py < rect.Max.Y; py++ {
		for px := rect.Min.X; px < rect.Max.X; px++ {
			lx := (float64(px) + 0.5) / r.k
			ly := (float64(py) + 0.5) / r.k
			if lx < it.X || ly < it.Y || lx >= it.X+it.W || ly >= it.Y+it.H {
				continue
			}
			if rounded && !inRoundedRect(lx, ly, it.X, it.Y, it.W, it.H, it.RadiusX, it.RadiusY) {
				continue
			}
			relX, relY := lx-it.OriginX, ly-it.OriginY
			if it.RepeatX {
				relX = math.Mod(relX, it.TileW)
				if relX < 0 {
					relX += it.TileW
				}
			} else if relX < 0 || relX >= it.TileW {
				continue
			}
			if it.RepeatY {
				relY = math.Mod(relY, it.TileH)
				if relY < 0 {
					relY += it.TileH
				}
			} else if relY < 0 || relY >= it.TileH {
				continue
			}
			sx := int(relX / it.TileW * float64(b.Dx()))
			sy := int(relY / it.TileH * float64(b.Dy()))
			if sx < 0 {
				sx = 0
			} else if sx >= b.Dx() {
				sx = b.Dx() - 1
			}
			if sy < 0 {
				sy = 0
			} else if sy >= b.Dy() {
				sy = b.Dy() - 1
			}
			src := color.NRGBAModel.Convert(img.At(b.Min.X+sx, b.Min.Y+sy)).(color.NRGBA)
			if opacity < 1 {
				src.A = uint8(math.Round(float64(src.A) * opacity))
			}
			if src.A == 0 {
				continue
			}
			i := r.dst.PixOffset(px, py)
			dst := color.NRGBA{R: r.dst.Pix[i], G: r.dst.Pix[i+1], B: r.dst.Pix[i+2], A: r.dst.Pix[i+3]}
			out := src
			if src.A != 255 {
				out = blendOver(dst, src)
			}
			r.dst.Pix[i] = out.R
			r.dst.Pix[i+1] = out.G
			r.dst.Pix[i+2] = out.B
			r.dst.Pix[i+3] = out.A
		}
	}
}

// gradient paints a linear-gradient background over the pixels already in the
// clip. Each pixel center inside the border box (rounded when the box has
// radii) takes the gradient color for its position along the gradient line
// and is composited source-over.
func (r *renderer) gradient(it layout.GradientItem) {
	if !(it.W > 0) || !(it.H > 0) || !(it.LineLen > 0) || len(it.Stops) == 0 || !(r.k > 0) {
		return
	}
	x0 := int(math.Floor(sane(it.X * r.k)))
	y0 := int(math.Floor(sane(it.Y * r.k)))
	x1 := int(math.Ceil(sane((it.X + it.W) * r.k)))
	y1 := int(math.Ceil(sane((it.Y + it.H) * r.k)))
	rect := image.Rect(x0, y0, x1, y1).Intersect(r.dst.Bounds())
	if rect.Empty() {
		return
	}
	rounded := it.RadiusX != [4]float64{} || it.RadiusY != [4]float64{}
	for py := rect.Min.Y; py < rect.Max.Y; py++ {
		for px := rect.Min.X; px < rect.Max.X; px++ {
			lx := (float64(px) + 0.5) / r.k
			ly := (float64(py) + 0.5) / r.k
			if lx < it.X || ly < it.Y || lx >= it.X+it.W || ly >= it.Y+it.H {
				continue
			}
			if rounded && !inRoundedRect(lx, ly, it.X, it.Y, it.W, it.H, it.RadiusX, it.RadiusY) {
				continue
			}
			src := it.ColorAt(it.Frac(lx, ly))
			if src.A == 0 {
				continue
			}
			i := r.dst.PixOffset(px, py)
			dst := color.NRGBA{R: r.dst.Pix[i], G: r.dst.Pix[i+1], B: r.dst.Pix[i+2], A: r.dst.Pix[i+3]}
			out := src
			if src.A != 255 {
				out = blendOver(dst, src)
			}
			r.dst.Pix[i] = out.R
			r.dst.Pix[i+1] = out.G
			r.dst.Pix[i+2] = out.B
			r.dst.Pix[i+3] = out.A
		}
	}
}

// inRoundedRect reports whether p lies inside a rectangle with elliptical
// corners. Radii are ordered top-left, top-right, bottom-right, bottom-left.
func inRoundedRect(px, py, x, y, w, h float64, rx, ry [4]float64) bool {
	if px < x || py < y || px >= x+w || py >= y+h {
		return false
	}
	// Corner regions: a point in a corner square is inside only when it is
	// inside that corner's ellipse.
	type corner struct{ cx, cy, rx, ry, dx, dy float64 }
	// dx/dy are the signs toward the outside of the box from the center.
	corners := [4]corner{
		{x + rx[0], y + ry[0], rx[0], ry[0], -1, -1},
		{x + w - rx[1], y + ry[1], rx[1], ry[1], 1, -1},
		{x + w - rx[2], y + h - ry[2], rx[2], ry[2], 1, 1},
		{x + rx[3], y + h - ry[3], rx[3], ry[3], -1, 1},
	}
	for _, c := range corners {
		if !(c.rx > 0 && c.ry > 0) {
			continue
		}
		if (px-c.cx)*c.dx > 0 && (py-c.cy)*c.dy > 0 {
			dx := (px - c.cx) / c.rx
			dy := (py - c.cy) / c.ry
			return dx*dx+dy*dy <= 1
		}
	}
	return true
}

// blendOver composites the non-premultiplied src over dst with the
// source-over operator. dst may be transparent: clip layers start fully
// transparent, so assuming an opaque dst would turn a faint overlay drawn
// into one (for example a 3% black shimmer gradient) into opaque black
// (Issue #677).
func blendOver(dst, src color.NRGBA) color.NRGBA {
	sa := uint32(src.A)
	da := uint32(dst.A) * (255 - sa) / 255
	oa := sa + da
	if oa == 0 {
		return color.NRGBA{}
	}
	mix := func(s, d uint8) uint8 {
		return uint8((uint32(s)*sa + uint32(d)*da + oa/2) / oa)
	}
	return color.NRGBA{R: mix(src.R, dst.R), G: mix(src.G, dst.G), B: mix(src.B, dst.B), A: uint8(oa)}
}

func (r *renderer) image(it layout.ImageItem) {
	// An unusable image is skipped, matching layout and render, rather
	// than failing the whole conversion.
	img, err := r.loadImage(it.Src, it.Dir)
	if err != nil {
		return
	}
	if it.ClipW > 0 && it.ClipH > 0 {
		r.pushClip(layout.ClipItem{X: it.ClipX, Y: it.ClipY, W: it.ClipW, H: it.ClipH})
		if r.err != nil {
			return
		}
		defer r.popClip()
	}
	x0, y0 := sane(it.X*r.k), sane(it.Y*r.k)
	x1, y1 := sane((it.X+it.W)*r.k), sane((it.Y+it.H)*r.k)
	dr := image.Rect(int(math.Round(x0)), int(math.Round(y0)), int(math.Round(x1)), int(math.Round(y1)))
	if dr.Empty() {
		return
	}
	var opts *draw.Options
	if a := it.Alpha(); a < 1 {
		// The mask is sampled in source coordinates; a uniform one has
		// no extent, so any SrcMaskP will do.
		opts = &draw.Options{SrcMask: image.NewUniform(color.Alpha{A: uint8(math.Round(a * 255))})}
	}
	draw.ApproxBiLinear.Scale(r.dst, dr, img, img.Bounds(), draw.Over, opts)
}

// loadImage decodes src (a file path resolved against dir, or a data: URI).
// Both successes and failures are cached: each distinct image is loaded at
// most once per conversion.
func (r *renderer) loadImage(src, dir string) (image.Image, error) {
	// A data URI is the same image wherever it appears; a file depends on
	// the directory.
	key := src
	if len(src) < 5 || !strings.EqualFold(src[:5], "data:") {
		key = dir + "\x00" + src
	}
	if r.cache == nil {
		// A renderer built directly (tests) gets a private cache.
		r.cache = newImageCache()
	}
	c := r.cache
	c.mu.Lock()
	defer c.mu.Unlock()
	if img, ok := c.images[key]; ok {
		return img, nil
	}
	if err, ok := c.failed[key]; ok {
		return nil, err
	}
	img, err := r.decodeImage(src, dir)
	if err != nil {
		c.failed[key] = err
		return nil, err
	}
	c.images[key] = img
	return img, nil
}

func (r *renderer) decodeImage(src, dir string) (image.Image, error) {
	data, isData, err := datauri.Decode(src)
	label := src
	if isData {
		label = "data URI"
	} else {
		p := src
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		data, err = filex.ReadUnder(r.rootDir, p, maxImageFileSize, r.allowExternal)
	}
	if err != nil {
		return nil, fmt.Errorf("raster: read image: %w", err)
	}
	cw, ch, cerr := svgimg.ConfigOfErr(data)
	if cerr != nil {
		return nil, fmt.Errorf("raster: decode image %s: %w", label, cerr)
	}
	cfg := image.Config{Width: cw, Height: ch}
	if cfg.Width > maxImageDim || cfg.Height > maxImageDim ||
		cfg.Width*cfg.Height > maxImagePixels {
		return nil, fmt.Errorf("raster: image %s too large (%dx%d)", label, cfg.Width, cfg.Height)
	}
	if r.cache.totalPixels+cfg.Width*cfg.Height > maxTotalImagePixels {
		return nil, fmt.Errorf("raster: image %s exceeds the total image budget of %d pixels", label, maxTotalImagePixels)
	}
	// Charge the decode to the image sub phase of load profiling
	// (Issue #627); without an active recorder no clock is read.
	var decodeStart time.Time
	if rec := loadprofile.Active(); rec != nil {
		decodeStart = time.Now()
		defer func() { rec.AddSub(loadprofile.PhaseImage, time.Since(decodeStart)) }()
	}
	img, err := svgimg.DecodeOf(data)
	if err != nil {
		return nil, fmt.Errorf("raster: decode image %s: %w", label, err)
	}
	r.cache.totalPixels += cfg.Width * cfg.Height
	return img, nil
}
