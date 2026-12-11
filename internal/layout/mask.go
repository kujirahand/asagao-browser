package layout

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/datauri"
	"github.com/kujirahand/asagao-browser/internal/filex"
	"github.com/kujirahand/asagao-browser/internal/svgimg"
)

// Mask painting (Issue #352). The supported pattern is the one icon
// systems such as Wikimedia Codex use: an element whose only paint
// is a background-color, clipped by a mask-image's alpha channel.
// The layouter pre-tints the mask image with the background color
// and emits it as an ordinary background-image primitive carrying a
// data URI, so every backend (raster, PDF, SVG, Gio) paints it with
// no mask support of its own. Masking of element content, multiple
// layers, gradient masks and mask-mode are not supported.

// maskApplies reports whether st's background color is painted
// through a mask image. Combinations with a background image or
// gradient keep the ordinary painting.
func maskApplies(st *css.Style) bool {
	return st != nil && st.MaskImage != "" && st.BackgroundColor != nil &&
		st.BackgroundImage == "" && st.BackgroundGradient == nil
}

// maskPrim builds the tinted-mask primitive for an element's border
// box. The mask positioning area is the border box (the CSS Masking
// initial mask-origin), unlike backgrounds, which use the padding
// box.
func (l *layouter) maskPrim(st *css.Style, boxX, boxY, boxW, boxH float64, rx, ry [4]float64) (prim, bool) {
	if !(boxW > 0) || !(boxH > 0) {
		return prim{}, false
	}
	src := st.MaskImage
	if strings.Contains(src, "://") && l.opt.DynamicMask != nil {
		src = l.opt.DynamicMask(src)
	}
	_, info := l.loadImage(src)
	if !info.ok || info.w <= 0 || info.h <= 0 {
		l.warnMask(st.MaskImage)
		return prim{}, false
	}
	imgW, imgH := float64(info.w)*0.75, float64(info.h)*0.75
	tw, th := tileSize(l.vp, st.MaskSize, st.MaskSizeW, st.MaskSizeH,
		st.MaskSizeWAuto, st.MaskSizeHAuto, st.FontSize.Value, st.RemBase(), imgW, imgH, boxW, boxH)
	if !(tw > 0) || !(th > 0) {
		return prim{}, false
	}
	// Rasterize at twice the display resolution so the icon stays
	// crisp in scaled output; the cap keeps a huge mask-size from
	// allocating an unbounded bitmap.
	pw := int(math.Ceil(tw / 0.75 * 2))
	ph := int(math.Ceil(th / 0.75 * 2))
	if pw < 1 {
		pw = 1
	}
	if ph < 1 {
		ph = 1
	}
	if pw > 2048 {
		pw = 2048
	}
	if ph > 2048 {
		ph = 2048
	}
	uri := l.tintedMask(src, *st.BackgroundColor, pw, ph)
	if uri == "" {
		l.warnMask(st.MaskImage)
		return prim{}, false
	}
	fs := st.FontSize.Value
	return prim{
		kind: pBgImage,
		x:    boxX, y: boxY, w: boxW, h: boxH,
		rx: rx, ry: ry,
		src: uri, dir: l.opt.BaseDir,
		ox: boxX + bgOffset(l.vp, st.MaskPosX, boxW, tw, fs, st.RemBase()),
		oy: boxY + bgOffset(l.vp, st.MaskPosY, boxH, th, fs, st.RemBase()),
		tw: tw, th: th,
		repX: st.MaskRepeatX, repY: st.MaskRepeatY,
	}, true
}

func (l *layouter) warnMask(src string) {
	if l.opt.Warn != nil {
		l.opt.Warn.Add("mask-image", src, "unusable mask image: "+src)
	}
}

// tintedMask returns a data URI PNG of the mask image tinted with
// col: the RGB channels are col's and each pixel's alpha is the
// mask's alpha times col's alpha (straight alpha, so antialiased
// edges do not pick up a dark fringe). Results, including failures
// (""), are cached per layouter.
func (l *layouter) tintedMask(src string, col css.Color, pw, ph int) string {
	if l.maskTint == nil {
		l.maskTint = map[string]string{}
	}
	key := fmt.Sprintf("%s|%g,%g,%g,%g|%dx%d", src, col.R, col.G, col.B, col.Alpha(), pw, ph)
	if uri, ok := l.maskTint[key]; ok {
		return uri
	}
	uri := ""
	if img := l.maskBitmap(src, pw, ph); img != nil {
		out := image.NewNRGBA(image.Rect(0, 0, pw, ph))
		cr, cg, cb := uint8(clamp01(col.R)*255+0.5), uint8(clamp01(col.G)*255+0.5), uint8(clamp01(col.B)*255+0.5)
		ca := col.Alpha()
		for y := 0; y < ph; y++ {
			for x := 0; x < pw; x++ {
				_, _, _, a := img.At(x, y).RGBA()
				alpha := float64(a>>8) / 255 * ca
				if alpha < 0 {
					alpha = 0
				}
				if alpha > 1 {
					alpha = 1
				}
				out.SetNRGBA(x, y, color.NRGBA{R: cr, G: cg, B: cb, A: uint8(alpha*255 + 0.5)})
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, out); err == nil {
			uri = "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
		}
	}
	l.maskTint[key] = uri
	return uri
}

// clamp01 clamps a css.Color channel (0..1) into range.
func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// maskBitmap decodes the mask source at pw x ph pixels: SVG sources
// are rasterized at exactly that size, raster images are decoded
// and scaled.
func (l *layouter) maskBitmap(src string, pw, ph int) image.Image {
	data, ok := l.imageBytes(src)
	if !ok {
		return nil
	}
	if svgimg.IsSVG(data) {
		img, err := svgimg.Rasterize(data, pw, ph)
		if err != nil {
			return nil
		}
		return img
	}
	dec, err := svgimg.DecodeOf(data)
	if err != nil {
		return nil
	}
	b := dec.Bounds()
	if b.Dx() == pw && b.Dy() == ph {
		return dec
	}
	dst := image.NewRGBA(image.Rect(0, 0, pw, ph))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), dec, b, draw.Src, nil)
	return dst
}

// imageBytes reads an image source's bytes under the same rules as
// loadImage: data URIs are decoded, files are opened under the
// document root, and remote URLs are refused (netload localizes
// them before layout ever sees them).
func (l *layouter) imageBytes(src string) ([]byte, bool) {
	if data, isData, err := datauri.Decode(src); isData {
		if err != nil {
			return nil, false
		}
		return data, true
	}
	if src == "" || strings.Contains(src, "://") || filex.IsNetworkPath(src) {
		return nil, false
	}
	resolved := src
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(l.opt.BaseDir, resolved)
	}
	root := l.opt.RootDir
	if root == "" {
		root = l.opt.BaseDir
	}
	f, err := filex.OpenUnder(root, resolved, l.opt.AllowExternalFiles)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(maxSVGFileBytes)))
	if err != nil {
		return nil, false
	}
	return data, true
}
