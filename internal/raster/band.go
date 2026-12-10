package raster

import (
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/text"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
)

// CheckPages applies the size limits and the total bitmap budget that
// RenderEach and RenderEachBanded check before drawing. A scale <= 0
// means the default scale.
func CheckPages(pages []*layout.Page, scale float64) error {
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
	return nil
}

// PagePixelWidth returns the bitmap width in pixels of p at scale.
func PagePixelWidth(p *layout.Page, scale float64) int {
	if scale <= 0 {
		scale = defaultScale
	}
	return int(math.Round(p.Width * scale))
}

// PagePixelHeight returns the bitmap height in pixels of p at scale.
func PagePixelHeight(p *layout.Page, scale float64) int {
	if scale <= 0 {
		scale = defaultScale
	}
	return int(math.Round(p.Height * scale))
}

// RenderEachBanded draws each page as horizontal bands of about bandPx
// pixels and hands every band to fn in order, so the whole page bitmap
// never exists at once. A band is an image whose Bounds is
// Rect(0, y0, width, y1); it is only valid during the call to fn. Every
// drawing primitive clips to the destination bounds, so the bands
// assemble to the same pixels RenderEach produces. Pages are processed
// sequentially. The limits are checked before any page is drawn.
func RenderEachBanded(pages []*layout.Page, fonts *text.FontSet, rootDir string, allowExternal bool, scale float64, bandPx int, fn func(page int, band *image.NRGBA) error) error {
	if scale <= 0 {
		scale = defaultScale
	}
	if err := CheckPages(pages, scale); err != nil {
		return err
	}
	cache := newImageCache()
	for i, p := range pages {
		if err := renderPageBanded(i, p, fonts, rootDir, allowExternal, scale, bandPx, cache, fn); err != nil {
			return err
		}
	}
	return nil
}

func renderPageBanded(index int, p *layout.Page, fonts *text.FontSet, rootDir string, allowExternal bool, scale float64, bandPx int, cache *imageCache, fn func(int, *image.NRGBA) error) error {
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
	w, h := int(math.Round(p.Width*scale)), int(math.Round(p.Height*scale))
	r.pageScale = p.Scale
	if r.pageScale <= 0 {
		r.pageScale = 1
	}
	r.k = scale * r.pageScale
	bandH := min(max(bandPx/w, 1), h)
	for y0 := 0; y0 < h; y0 += bandH {
		y1 := min(y0+bandH, h)
		band := image.NewNRGBA(image.Rect(0, y0, w, y1))
		draw.Draw(band, band.Bounds(), image.White, image.Point{}, draw.Src)
		r.dst = band
		r.stack = r.stack[:0]
		r.clipPixels = 0
		r.err = nil
		for _, it := range p.Items {
			if r.err != nil {
				break
			}
			r.item(it)
		}
		for len(r.stack) > 0 {
			r.popClip()
		}
		if r.err != nil {
			return r.err
		}
		if err := fn(index, band); err != nil {
			return err
		}
	}
	return nil
}
