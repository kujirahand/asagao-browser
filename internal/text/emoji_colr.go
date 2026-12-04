package text

import (
	"encoding/binary"
	"image"
	"image/color"
	"io"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

type emojiLayer struct {
	glyph sfnt.GlyphIndex
	color color.NRGBA
}

type emojiLayers struct {
	font   *sfnt.Font
	glyphs map[uint16][]emojiLayer
}

// parseEmojiLayers reads the COLR v0 records, which are also present in
// Segoe UI Emoji's COLR v1 table, and resolves colors from CPAL palette 0.
func parseEmojiLayers(src io.ReaderAt, colr, cpal []byte) (*emojiLayers, error) {
	if len(colr) < 14 || len(cpal) < 14 || binary.BigEndian.Uint16(colr) > 1 {
		return nil, errNotEmoji
	}
	u16, u32 := binary.BigEndian.Uint16, binary.BigEndian.Uint32
	baseCount, layerCount := int(u16(colr[2:])), int(u16(colr[12:]))
	bases, ok := emojiTableRecords(colr, u32(colr[4:]), baseCount, 6)
	if !ok {
		return nil, errNotEmoji
	}
	layers, ok := emojiTableRecords(colr, u32(colr[8:]), layerCount, 4)
	if !ok {
		return nil, errNotEmoji
	}
	entryCount, paletteCount, colorCount := int(u16(cpal[2:])), int(u16(cpal[4:])), int(u16(cpal[6:]))
	firstColor := int(u16(cpal[12:]))
	colors, ok := emojiTableRecords(cpal, u32(cpal[8:]), colorCount, 4)
	if !ok || paletteCount == 0 || firstColor+entryCount > colorCount {
		return nil, errNotEmoji
	}
	f, err := sfnt.ParseReaderAt(src)
	if err != nil {
		return nil, err
	}
	allLayers := make([]emojiLayer, layerCount)
	for i := range allLayers {
		rec := layers[i*4:]
		glyph, palette := u16(rec), int(u16(rec[2:]))
		col := color.NRGBA{A: 255} // COLR foreground color fallback.
		if palette < entryCount {
			bgra := colors[(firstColor+palette)*4:]
			col = color.NRGBA{R: bgra[2], G: bgra[1], B: bgra[0], A: bgra[3]}
		}
		allLayers[i] = emojiLayer{sfnt.GlyphIndex(glyph), col}
	}
	out := &emojiLayers{font: f, glyphs: make(map[uint16][]emojiLayer, baseCount)}
	for i := 0; i < baseCount; i++ {
		rec := bases[i*6:]
		first, count := int(u16(rec[2:])), int(u16(rec[4:]))
		if count > 0 && count <= 256 && first+count <= len(allLayers) {
			out.glyphs[u16(rec)] = allLayers[first : first+count]
		}
	}
	if len(out.glyphs) == 0 {
		return nil, errNotEmoji
	}
	return out, nil
}

func emojiTableRecords(table []byte, offset uint32, count, size int) ([]byte, bool) {
	end := uint64(offset) + uint64(count*size)
	if end > uint64(len(table)) {
		return nil, false
	}
	return table[offset:end], true
}

func (e *emojiLayers) rasterize(gid uint16) *EmojiGlyph {
	const ppem = 96
	layers := e.glyphs[gid]
	outlines := make([]sfnt.Segments, len(layers))
	var bounds image.Rectangle
	var buf sfnt.Buffer
	for i, layer := range layers {
		segs, err := e.font.LoadGlyph(&buf, layer.glyph, fixed.I(ppem), nil)
		if err != nil || len(segs) == 0 {
			continue
		}
		outlines[i] = append(sfnt.Segments(nil), segs...)
		b := segs.Bounds()
		bounds = bounds.Union(image.Rect(b.Min.X.Floor(), b.Min.Y.Floor(), b.Max.X.Ceil(), b.Max.Y.Ceil()))
	}
	if bounds.Empty() || bounds.Dx() > 512 || bounds.Dy() > 512 {
		return nil
	}
	img := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	var mask vector.Rasterizer
	point := func(p fixed.Point26_6) (float32, float32) {
		return float32(p.X)/64 - float32(bounds.Min.X), float32(p.Y)/64 - float32(bounds.Min.Y)
	}
	for i, segs := range outlines {
		if len(segs) == 0 {
			continue
		}
		mask.Reset(bounds.Dx(), bounds.Dy())
		for _, s := range segs {
			x, y := point(s.Args[0])
			switch s.Op {
			case sfnt.SegmentOpMoveTo:
				mask.ClosePath()
				mask.MoveTo(x, y)
			case sfnt.SegmentOpLineTo:
				mask.LineTo(x, y)
			case sfnt.SegmentOpQuadTo:
				x1, y1 := point(s.Args[1])
				mask.QuadTo(x, y, x1, y1)
			case sfnt.SegmentOpCubeTo:
				x1, y1 := point(s.Args[1])
				x2, y2 := point(s.Args[2])
				mask.CubeTo(x, y, x1, y1, x2, y2)
			}
		}
		mask.ClosePath()
		mask.Draw(img, img.Bounds(), image.NewUniform(layers[i].color), image.Point{})
	}
	return &EmojiGlyph{Image: img, OriginX: float64(bounds.Min.X), OriginY: -float64(bounds.Max.Y), PPEM: ppem}
}
