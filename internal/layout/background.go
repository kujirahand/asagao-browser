package layout

import (
	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// reserveBackground reserves primitive slots that sit behind an element's
// content: the box shadows, then the background color, then the background
// image. imageSlot is -1 when the element has no background-image. The
// slots are filled once the border box is known.
func (l *layouter) reserveBackground(st *css.Style) (shadowSlots []int, colorSlot, imageSlot int) {
	for i := 0; i < l.shadowSlotCount(st); i++ {
		shadowSlots = append(shadowSlots, l.reserve())
	}
	colorSlot = l.reserve()
	imageSlot = -1
	if st != nil && (st.BackgroundImage != "" || st.BackgroundGradient != nil) {
		imageSlot = l.reserve()
	}
	return shadowSlots, colorSlot, imageSlot
}

// bgBox resolves one background box kind (border / padding / content)
// against an element's border box and its border/padding widths
// (Issue #370 stage 3). Sizes are clamped at zero.
func bgBox(kind int, boxX, boxY, boxW, boxH float64, bm boxm) (x, y, w, h float64) {
	switch kind {
	case css.BgBoxPadding:
		return boxX + bm.b[css.Left], boxY + bm.b[css.Top],
			max(boxW-bm.b[css.Left]-bm.b[css.Right], 0), max(boxH-bm.b[css.Top]-bm.b[css.Bottom], 0)
	case css.BgBoxContent:
		l, t := bm.b[css.Left]+bm.p[css.Left], bm.b[css.Top]+bm.p[css.Top]
		r, b := bm.b[css.Right]+bm.p[css.Right], bm.b[css.Bottom]+bm.p[css.Bottom]
		return boxX + l, boxY + t, max(boxW-l-r, 0), max(boxH-t-b, 0)
	}
	return boxX, boxY, boxW, boxH
}

// clipRect returns the background clipping box of st and its radii.
// Each corner radius shrinks by the insets on its own two sides, so
// asymmetric borders or paddings round inner corners correctly.
func clipRect(st *css.Style, boxX, boxY, boxW, boxH float64, bm boxm, rx, ry [4]float64) (x, y, w, h float64, crx, cry [4]float64) {
	x, y, w, h = bgBox(st.BackgroundClip, boxX, boxY, boxW, boxH, bm)
	l, t := x-boxX, y-boxY
	r, b := (boxX+boxW)-(x+w), (boxY+boxH)-(y+h)
	dx := [4]float64{l, r, r, l} // TL, TR, BR, BL
	dy := [4]float64{t, t, b, b}
	for i := 0; i < 4; i++ {
		crx[i] = max(rx[i]-dx[i], 0)
		cry[i] = max(ry[i]-dy[i], 0)
		if crx[i] == 0 || cry[i] == 0 {
			crx[i], cry[i] = 0, 0
		}
	}
	return x, y, w, h, crx, cry
}

// finishBackground writes the background color and image into slots reserved
// by reserveBackground. box is the border box; bm supplies the border widths
// that inset the padding box (the positioning area). n is the element the
// background belongs to, recorded as the source of the primitives.
func (l *layouter) finishBackground(n *dom.Node, st *css.Style, shadowSlots []int, colorSlot, imageSlot int, boxX, boxY, boxW, boxH float64, bm boxm, rx, ry [4]float64) {
	for i, p := range l.shadowPrims(n, st, boxX, boxY, boxW, boxH, rx, ry) {
		if i < len(shadowSlots) {
			l.prims[shadowSlots[i]] = p
		}
	}
	if st.BackgroundColor != nil && boxH > 0 && boxW > 0 {
		if maskApplies(st) {
			// A masked background color paints only through the mask
			// image; if the mask cannot be produced the color slot
			// stays empty rather than falling back to a solid fill
			// (the solid fill is the black-square bug of Issue #352).
			if p, ok := l.maskPrim(st, boxX, boxY, boxW, boxH, rx, ry); ok {
				p.from = n
				l.prims[colorSlot] = p
			}
		} else if cx, cy, cw, ch, crx, cry := clipRect(st, boxX, boxY, boxW, boxH, bm, rx, ry); cw > 0 && ch > 0 {
			l.prims[colorSlot] = prim{kind: pFill, x: cx, y: cy, w: cw, h: ch, color: *st.BackgroundColor, rx: crx, ry: cry, from: n}
		}
	}
	if imageSlot >= 0 && l.opt.Boxes == nil {
		if p, ok := l.imagePrim(st, boxX, boxY, boxW, boxH, bm, rx, ry); ok {
			p.from = n
			l.prims[imageSlot] = p
		}
	}
}

// emitBackground paints a background in place. Use it when the background is
// emitted immediately before the element's own content (table cells).
func (l *layouter) emitBackground(n *dom.Node, st *css.Style, boxX, boxY, boxW, boxH float64, bm boxm, rx, ry [4]float64) {
	for _, p := range l.shadowPrims(n, st, boxX, boxY, boxW, boxH, rx, ry) {
		l.emit(p)
	}
	if st.BackgroundColor != nil && boxH > 0 && boxW > 0 {
		if maskApplies(st) {
			if p, ok := l.maskPrim(st, boxX, boxY, boxW, boxH, rx, ry); ok {
				p.from = n
				l.emit(p)
			}
		} else if cx, cy, cw, ch, crx, cry := clipRect(st, boxX, boxY, boxW, boxH, bm, rx, ry); cw > 0 && ch > 0 {
			l.emit(prim{kind: pFill, x: cx, y: cy, w: cw, h: ch, color: *st.BackgroundColor, rx: crx, ry: cry, from: n})
		}
	}
	if l.opt.Boxes == nil && (st.BackgroundImage != "" || st.BackgroundGradient != nil) {
		if p, ok := l.imagePrim(st, boxX, boxY, boxW, boxH, bm, rx, ry); ok {
			p.from = n
			l.emit(p)
		}
	}
}

// imagePrim builds the background-image primitive: the gradient when there is
// one (it wins over a url(), though css keeps the two exclusive), else the
// image.
func (l *layouter) imagePrim(st *css.Style, boxX, boxY, boxW, boxH float64, bm boxm, rx, ry [4]float64) (prim, bool) {
	if st.BackgroundGradient != nil {
		return gradPrim(l.vp, st, boxX, boxY, boxW, boxH, bm, rx, ry)
	}
	return l.bgPrim(st, boxX, boxY, boxW, boxH, bm, rx, ry)
}

// bgPrim builds a background-image primitive. The image is loaded with the
// same rules and the same per-source cache as <img> (see loadImage), so
// repeating a thead background on later pages does not read it again. The
// tile is sized against the background-origin box and positioned from
// its top-left; the clip is the background-clip box.
func (l *layouter) bgPrim(st *css.Style, boxX, boxY, boxW, boxH float64, bm boxm, rx, ry [4]float64) (prim, bool) {
	if st.BackgroundImage == "" || !(boxW > 0) || !(boxH > 0) {
		return prim{}, false
	}
	path, info := l.loadImage(st.BackgroundImage)
	if !info.ok || info.w <= 0 || info.h <= 0 {
		return prim{}, false
	}
	imgW, imgH := float64(info.w)*0.75, float64(info.h)*0.75
	// The positioning area is the background-origin box; the clip is
	// the background-clip box (Issue #370 stage 3).
	padX, padY, padW, padH := bgBox(st.BackgroundOrigin, boxX, boxY, boxW, boxH, bm)
	tw, th := bgTileSize(l.vp, st, imgW, imgH, padW, padH)
	if !(tw > 0) || !(th > 0) {
		return prim{}, false
	}
	cx, cy, cw, ch, crx, cry := clipRect(st, boxX, boxY, boxW, boxH, bm, rx, ry)
	if !(cw > 0) || !(ch > 0) {
		return prim{}, false
	}
	fs := st.FontSize.Value
	return prim{
		kind: pBgImage,
		x:    cx, y: cy, w: cw, h: ch,
		rx: crx, ry: cry,
		src: path, dir: l.opt.BaseDir,
		ox: padX + bgOffset(l.vp, st.BackgroundPosX, padW, tw, fs, st.RemBase()),
		oy: padY + bgOffset(l.vp, st.BackgroundPosY, padH, th, fs, st.RemBase()),
		tw: tw, th: th,
		repX: st.BackgroundRepeatX, repY: st.BackgroundRepeatY,
	}, true
}

// bgTileSize resolves background-size against the padding box. auto uses the
// intrinsic size in points (pixels × 0.75), the same scale as <img>.
func bgTileSize(vp css.Viewport, st *css.Style, imgW, imgH, areaW, areaH float64) (float64, float64) {
	return tileSize(vp, st.BackgroundSize, st.BackgroundSizeW, st.BackgroundSizeH,
		st.BackgroundSizeWAuto, st.BackgroundSizeHAuto, st.FontSize.Value, st.RemBase(), imgW, imgH, areaW, areaH)
}

// tileSize resolves a background-size / mask-size value set against an
// area. It is bgTileSize parameterized on the size fields so mask-size
// shares the exact sizing rules.
func tileSize(vp css.Viewport, kind int, wLen, hLen css.Length, wAuto, hAuto bool, fs, rootFS, imgW, imgH, areaW, areaH float64) (float64, float64) {
	if !(imgW > 0) || !(imgH > 0) {
		return 0, 0
	}
	switch kind {
	case css.BgSizeCover:
		if !(areaW > 0) || !(areaH > 0) {
			return 0, 0
		}
		s := areaW / imgW
		if areaH/imgH > s {
			s = areaH / imgH
		}
		return imgW * s, imgH * s
	case css.BgSizeContain:
		if !(areaW > 0) || !(areaH > 0) {
			return 0, 0
		}
		s := areaW / imgW
		if areaH/imgH < s {
			s = areaH / imgH
		}
		return imgW * s, imgH * s
	case css.BgSizeLengths:
		var tw, th float64
		wSet := !wAuto
		hSet := !hAuto
		if wSet {
			tw = wLen.ResolveVP(vp, fs, rootFS, areaW)
		}
		if hSet {
			th = hLen.ResolveVP(vp, fs, rootFS, areaH)
		}
		// An explicit zero on either axis paints nothing; the intrinsic
		// fallback is only for a genuinely auto axis.
		if (wSet && !(tw > 0)) || (hSet && !(th > 0)) {
			return 0, 0
		}
		switch {
		case wSet && hSet:
			return tw, th
		case wSet:
			return tw, imgH * tw / imgW
		case hSet:
			return imgW * th / imgH, th
		default:
			return imgW, imgH
		}
	default:
		return imgW, imgH
	}
}

// bgOffset resolves one background-position axis. Percentages use the CSS
// formula (area - tile) * p, not a fraction of the area alone, and a
// calc() with a percentage term resolves its percentage against the same
// (area - tile) base, as in browsers.
func bgOffset(vp css.Viewport, l css.Length, area, tile, fontSize, rootFS float64) float64 {
	if l.HasPercent() {
		return l.ResolveVP(vp, fontSize, rootFS, area-tile)
	}
	return l.ResolveVP(vp, fontSize, rootFS, area)
}
