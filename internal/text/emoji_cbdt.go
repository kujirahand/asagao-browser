package text

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"io"
)

// CBDT/CBLC bitmaps (Google's Noto Color Emoji). CBLC indexes where each
// glyph's data sits inside CBDT; only the strike with the largest ppem is
// used, and only PNG glyph data (image formats 17 and 18) is supported.

// cbdtGlyph is one glyph's data range inside the CBDT table.
type cbdtGlyph struct {
	start, end uint32 // relative to the CBDT table
	format     uint16 // image format: 17 (5 byte metrics) or 18 (8 byte metrics)
}

func (g cbdtGlyph) metricsLen() uint32 {
	if g.format == 18 {
		return 8
	}
	return 5
}

// parseCBDT builds the glyph ranges of the largest strike in cblc. cbdtLen
// is the size of the CBDT table. It returns the ranges (indexed by glyph ID)
// and the strike's ppem.
func parseCBDT(cblc []byte, cbdtLen int64, numGlyphs int) ([]cbdtGlyph, float64, error) {
	if len(cblc) < 8 || cbdtLen < 4 {
		return nil, 0, errNotEmoji
	}
	ns := int(binary.BigEndian.Uint32(cblc[4:]))
	if ns <= 0 || ns > 64 || 8+ns*48 > len(cblc) {
		return nil, 0, errNotEmoji
	}
	best, bestRec := 0, -1
	for i := 0; i < ns; i++ {
		if p := int(cblc[8+i*48+44]); p > best {
			best, bestRec = p, 8+i*48
		}
	}
	if bestRec < 0 {
		return nil, 0, errNotEmoji
	}
	rec := cblc[bestRec:]
	arrOff := int64(binary.BigEndian.Uint32(rec))
	nsub := int64(binary.BigEndian.Uint32(rec[8:]))
	if nsub <= 0 || nsub > 1<<16 || arrOff+nsub*8 > int64(len(cblc)) {
		return nil, 0, errNotEmoji
	}
	glyphs := make([]cbdtGlyph, numGlyphs)
	found := false
	for i := int64(0); i < nsub; i++ {
		ent := cblc[arrOff+i*8:]
		first, last := int(binary.BigEndian.Uint16(ent)), int(binary.BigEndian.Uint16(ent[2:]))
		subOff := arrOff + int64(binary.BigEndian.Uint32(ent[4:]))
		if last < first || subOff < 0 || subOff+8 > int64(len(cblc)) {
			continue
		}
		sub := cblc[subOff:]
		indexFmt, imgFmt := binary.BigEndian.Uint16(sub), binary.BigEndian.Uint16(sub[2:])
		imgOff := int64(binary.BigEndian.Uint32(sub[4:]))
		if imgFmt != 17 && imgFmt != 18 {
			continue
		}
		n := last - first + 2 // offsets, one more than glyphs
		var at func(k int) int64
		switch indexFmt {
		case 1:
			if subOff+8+int64(n)*4 > int64(len(cblc)) {
				continue
			}
			at = func(k int) int64 { return int64(binary.BigEndian.Uint32(sub[8+k*4:])) }
		case 3:
			if subOff+8+int64(n)*2 > int64(len(cblc)) {
				continue
			}
			at = func(k int) int64 { return int64(binary.BigEndian.Uint16(sub[8+k*2:])) }
		default:
			continue
		}
		for g := first; g <= last; g++ {
			if g <= 0 || g >= numGlyphs {
				continue
			}
			s, e := imgOff+at(g-first), imgOff+at(g-first+1)
			if e <= s || e > cbdtLen {
				continue
			}
			glyphs[g] = cbdtGlyph{start: uint32(s), end: uint32(e), format: imgFmt}
			found = true
		}
	}
	if !found {
		return nil, 0, errNotEmoji
	}
	return glyphs, float64(best), nil
}

func (e *EmojiFont) hasCBDT(gid uint16) bool {
	if int(gid) >= len(e.cbdt) {
		return false
	}
	g := e.cbdt[gid]
	return g.end > g.start && g.end-g.start > g.metricsLen()
}

func (e *EmojiFont) loadCBDT(gid uint16) *EmojiGlyph {
	if !e.hasCBDT(gid) {
		return nil
	}
	g := e.cbdt[gid]
	n := int64(g.end) - int64(g.start)
	if n > maxEmojiPNG+8 {
		return nil
	}
	b := make([]byte, n)
	if _, err := e.f.ReadAt(b, e.cbdtOff+int64(g.start)); err != nil && err != io.EOF {
		return nil
	}
	// The metrics are followed by a u32 data length and then the PNG data.
	rest := b[g.metricsLen():]
	if len(rest) < 4 {
		return nil
	}
	pngLen := int64(binary.BigEndian.Uint32(rest))
	if pngLen <= 0 || 4+pngLen > int64(len(rest)) {
		return nil
	}
	data := rest[4 : 4+pngLen]
	if !bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G'}) {
		return nil
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > 512 || cfg.Height > 512 {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	height, bearingX, bearingY := float64(b[0]), float64(int8(b[2])), float64(int8(b[3]))
	return &EmojiGlyph{Image: img, OriginX: bearingX, OriginY: bearingY - height, PPEM: e.ppem}
}
