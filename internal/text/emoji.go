package text

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Color emoji support for sbix bitmaps, COLR/CPAL layered outlines and
// CBDT/CBLC bitmaps (emoji_cbdt.go).
//
// Such a font stores each emoji as a PNG bitmap, not as outlines, so it
// cannot be drawn through Face. EmojiFont reads just what is needed from the
// file with ReadAt (the font is ~190 MB, so it is never loaded whole): the
// cmap, the horizontal advances, and the sbix strike with the largest ppem.
// Decoded bitmaps are cached.

const (
	maxEmojiPNG     = 4 << 20 // bytes of one glyph's PNG
	maxEmojiCache   = 512     // decoded bitmaps kept
	maxSbixNumGlyph = 1 << 16
)

// EmojiGlyph is one color emoji bitmap. The bitmap's lower-left corner sits
// at (OriginX, OriginY) font pixels from the pen position on the baseline
// (OriginY is up), at PPEM pixels per em.
type EmojiGlyph struct {
	Image            image.Image
	OriginX, OriginY float64
	PPEM             float64
}

// EmojiFont is a color emoji font.
type EmojiFont struct {
	f    *os.File
	upem float64
	ppem float64

	cmap       []byte // the chosen format 12 subtable
	numGlyphs  int
	hmtx       []byte
	numHMetric int
	strikeOff  int64    // file offset of the chosen strike
	glyphOff   []uint32 // glyph data offsets, relative to the strike
	layers     *emojiLayers
	cbdt       []cbdtGlyph // CBDT glyph ranges by glyph ID; nil unless CBDT
	cbdtOff    int64       // file offset of the CBDT table

	mu    sync.Mutex
	cache map[uint16]*EmojiGlyph
	miss  map[uint16]bool
}

// OpenEmojiFont opens a font with usable sbix, COLR/CPAL or CBDT/CBLC emoji glyphs.
func OpenEmojiFont(path string) (*EmojiFont, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	e, err := parseEmojiFont(f)
	if err != nil {
		f.Close()
		return nil, err
	}
	return e, nil
}

var errNotEmoji = errors.New("text: not a supported color emoji font")

func parseEmojiFont(f *os.File) (*EmojiFont, error) {
	var hdr [12]byte
	if _, err := f.ReadAt(hdr[:], 0); err != nil {
		return nil, err
	}
	dirOff := int64(0)
	if string(hdr[:4]) == "ttcf" {
		if binary.BigEndian.Uint32(hdr[8:]) == 0 {
			return nil, errNotEmoji
		}
		var o [4]byte
		if _, err := f.ReadAt(o[:], 12); err != nil {
			return nil, err
		}
		dirOff = int64(binary.BigEndian.Uint32(o[:]))
		if _, err := f.ReadAt(hdr[:], dirOff); err != nil {
			return nil, err
		}
	}
	nt := int(binary.BigEndian.Uint16(hdr[4:]))
	dir := make([]byte, nt*16)
	if _, err := f.ReadAt(dir, dirOff+12); err != nil {
		return nil, err
	}
	type tbl struct{ off, n int64 }
	tabs := map[string]tbl{}
	for i := 0; i < nt; i++ {
		r := dir[i*16:]
		tabs[string(r[:4])] = tbl{int64(binary.BigEndian.Uint32(r[8:])), int64(binary.BigEndian.Uint32(r[12:]))}
	}
	read := func(tag string, max int64) ([]byte, error) {
		t, ok := tabs[tag]
		if !ok || t.n <= 0 || t.n > max {
			return nil, errNotEmoji
		}
		b := make([]byte, t.n)
		if _, err := f.ReadAt(b, t.off); err != nil && err != io.EOF {
			return nil, err
		}
		return b, nil
	}
	e := &EmojiFont{f: f, cache: map[uint16]*EmojiGlyph{}, miss: map[uint16]bool{}}
	head, err := read("head", 1<<10)
	if err != nil || len(head) < 20 {
		return nil, errNotEmoji
	}
	e.upem = float64(binary.BigEndian.Uint16(head[18:]))
	maxp, err := read("maxp", 1<<10)
	if err != nil || len(maxp) < 6 {
		return nil, errNotEmoji
	}
	e.numGlyphs = int(binary.BigEndian.Uint16(maxp[4:]))
	hhea, err := read("hhea", 1<<10)
	if err != nil || len(hhea) < 36 {
		return nil, errNotEmoji
	}
	e.numHMetric = int(binary.BigEndian.Uint16(hhea[34:]))
	if e.hmtx, err = read("hmtx", 4<<20); err != nil {
		return nil, err
	}
	cm, err := read("cmap", 16<<20)
	if err != nil {
		return nil, err
	}
	if e.cmap = pickCmap12(cm); e.cmap == nil {
		return nil, errNotEmoji
	}
	if e.upem <= 0 || e.numGlyphs <= 0 || e.numGlyphs > maxSbixNumGlyph {
		return nil, errNotEmoji
	}
	st, ok := tabs["sbix"]
	if !ok {
		colr, err := read("COLR", 16<<20)
		var cpal []byte
		if err == nil {
			cpal, err = read("CPAL", 1<<20)
		}
		if err == nil {
			e.layers, err = parseEmojiLayers(f, colr, cpal)
			if err == nil {
				return e, nil
			}
		}
		// No usable COLR/CPAL: try CBDT/CBLC (Noto Color Emoji).
		cbdtT, ok := tabs["CBDT"]
		if !ok {
			return nil, err
		}
		cblc, cerr := read("CBLC", 16<<20)
		if cerr != nil {
			return nil, err
		}
		glyphs, ppem, cerr := parseCBDT(cblc, cbdtT.n, e.numGlyphs)
		if cerr != nil {
			return nil, cerr
		}
		e.layers, e.cbdt, e.cbdtOff, e.ppem = nil, glyphs, cbdtT.off, ppem
		return e, nil
	}
	var sh [8]byte
	if _, err := f.ReadAt(sh[:], st.off); err != nil {
		return nil, errNotEmoji
	}
	ns := int(binary.BigEndian.Uint32(sh[4:]))
	if ns <= 0 || ns > 64 {
		return nil, errNotEmoji
	}
	offs := make([]byte, ns*4)
	if _, err := f.ReadAt(offs, st.off+8); err != nil {
		return nil, errNotEmoji
	}
	best, bestOff := 0, int64(0)
	for i := 0; i < ns; i++ {
		so := st.off + int64(binary.BigEndian.Uint32(offs[i*4:]))
		var ph [2]byte
		if _, err := f.ReadAt(ph[:], so); err != nil {
			continue
		}
		if p := int(binary.BigEndian.Uint16(ph[:])); p > best {
			best, bestOff = p, so
		}
	}
	if best == 0 {
		return nil, errNotEmoji
	}
	e.ppem, e.strikeOff = float64(best), bestOff
	raw := make([]byte, 4*(e.numGlyphs+1))
	if _, err := f.ReadAt(raw, bestOff+4); err != nil {
		return nil, errNotEmoji
	}
	e.glyphOff = make([]uint32, e.numGlyphs+1)
	for i := range e.glyphOff {
		e.glyphOff[i] = binary.BigEndian.Uint32(raw[i*4:])
	}
	return e, nil
}

// pickCmap12 returns the first format 12 subtable of a cmap table that
// covers the full Unicode range (platform 3/10 or platform 0).
func pickCmap12(cm []byte) []byte {
	if len(cm) < 4 {
		return nil
	}
	n := int(binary.BigEndian.Uint16(cm[2:]))
	for i := 0; i < n && 4+i*8+8 <= len(cm); i++ {
		r := cm[4+i*8:]
		plat, enc := binary.BigEndian.Uint16(r), binary.BigEndian.Uint16(r[2:])
		if !(plat == 3 && enc == 10) && plat != 0 {
			continue
		}
		o := int(binary.BigEndian.Uint32(r[4:]))
		if o < 0 || o+16 > len(cm) || binary.BigEndian.Uint16(cm[o:]) != 12 {
			continue
		}
		l := int(binary.BigEndian.Uint32(cm[o+4:]))
		if l < 16 || o+l > len(cm) {
			continue
		}
		return cm[o : o+l]
	}
	return nil
}

// glyphID maps r through the format 12 subtable; 0 means no glyph.
func (e *EmojiFont) glyphID(r rune) uint16 {
	t := e.cmap
	n := int(binary.BigEndian.Uint32(t[12:]))
	if n < 0 || 16+n*12 > len(t) {
		return 0
	}
	c := uint32(r)
	i := sort.Search(n, func(i int) bool { return binary.BigEndian.Uint32(t[16+i*12+4:]) >= c })
	if i >= n {
		return 0
	}
	g := t[16+i*12:]
	start := binary.BigEndian.Uint32(g)
	if c < start {
		return 0
	}
	id := binary.BigEndian.Uint32(g[8:]) + (c - start)
	if id == 0 || id >= uint32(e.numGlyphs) {
		return 0
	}
	return uint16(id)
}

// Has reports whether the font has a bitmap for r.
func (e *EmojiFont) Has(r rune) bool {
	if e == nil {
		return false
	}
	gid := e.glyphID(r)
	return gid != 0 && e.hasData(gid)
}

func (e *EmojiFont) hasData(gid uint16) bool {
	if e.layers != nil {
		return len(e.layers.glyphs[gid]) > 0
	}
	if e.cbdt != nil {
		return e.hasCBDT(gid)
	}
	return e.glyphOff[int(gid)+1] > e.glyphOff[gid]+8
}

// Advance returns the advance of r in points at the given font size.
func (e *EmojiFont) Advance(r rune, size float64) float64 {
	gid := int(e.glyphID(r))
	k := gid
	if k >= e.numHMetric {
		k = e.numHMetric - 1
	}
	if k < 0 || k*4+2 > len(e.hmtx) {
		return size
	}
	return float64(binary.BigEndian.Uint16(e.hmtx[k*4:])) / e.upem * size
}

// Glyph returns the bitmap for r, or nil when there is none.
func (e *EmojiFont) Glyph(r rune) *EmojiGlyph {
	if e == nil {
		return nil
	}
	gid := e.glyphID(r)
	if gid == 0 {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if g, ok := e.cache[gid]; ok {
		return g
	}
	if e.miss[gid] {
		return nil
	}
	g := e.load(gid, 0)
	if g == nil {
		e.miss[gid] = true
		return nil
	}
	if len(e.cache) >= maxEmojiCache {
		for k := range e.cache {
			delete(e.cache, k)
			break
		}
	}
	e.cache[gid] = g
	return g
}

func (e *EmojiFont) load(gid uint16, depth int) *EmojiGlyph {
	if depth > 2 || int(gid) >= e.numGlyphs || !e.hasData(gid) {
		return nil
	}
	if e.layers != nil {
		return e.layers.rasterize(gid)
	}
	if e.cbdt != nil {
		return e.loadCBDT(gid)
	}
	start, end := e.glyphOff[gid], e.glyphOff[int(gid)+1]
	n := int64(end) - int64(start)
	if n <= 8 || n > maxEmojiPNG+8 {
		return nil
	}
	b := make([]byte, n)
	if _, err := e.f.ReadAt(b, e.strikeOff+int64(start)); err != nil && err != io.EOF {
		return nil
	}
	ox, oy := int16(binary.BigEndian.Uint16(b)), int16(binary.BigEndian.Uint16(b[2:]))
	switch string(b[4:8]) {
	case "dupe":
		if len(b) < 10 {
			return nil
		}
		return e.load(binary.BigEndian.Uint16(b[8:]), depth+1)
	case "png ":
		cfg, err := png.DecodeConfig(bytes.NewReader(b[8:]))
		if err != nil || cfg.Width > 512 || cfg.Height > 512 {
			return nil
		}
		img, err := png.Decode(bytes.NewReader(b[8:]))
		if err != nil {
			return nil
		}
		return &EmojiGlyph{Image: img, OriginX: float64(ox), OriginY: float64(oy), PPEM: e.ppem}
	}
	return nil
}

// Close releases the font file.
func (e *EmojiFont) Close() error { return e.f.Close() }

// findEmojiFont searches dirs for a supported color emoji font.
func findEmojiFont(dirs []string) *EmojiFont {
	for _, d := range dirs {
		for _, p := range listFontFiles(d) {
			name := strings.ToLower(filepath.Base(p))
			if !strings.Contains(name, "emoji") && name != "seguiemj.ttf" {
				continue
			}
			if e, err := OpenEmojiFont(p); err == nil {
				return e
			}
		}
	}
	return nil
}

// emojiFontCandidates returns every file in dirs whose name marks it as
// an emoji font, in search order.
func emojiFontCandidates(dirs []string) []string {
	var paths []string
	for _, d := range dirs {
		for _, p := range listFontFiles(d) {
			name := strings.ToLower(filepath.Base(p))
			if strings.Contains(name, "emoji") || name == "seguiemj.ttf" {
				paths = append(paths, p)
			}
		}
	}
	return paths
}

// isEmojiRune reports whether r is worth trying in the emoji font: the
// pictographic ranges, not letters and digits that the emoji font also holds
// for keycap sequences.
func isEmojiRune(r rune) bool {
	switch {
	case r >= 0x1F000 && r <= 0x1FAFF:
		return true
	case r >= 0x2190 && r <= 0x2BFF:
		return true
	case r == 0x00A9 || r == 0x00AE || r == 0x203C || r == 0x2049 || r == 0x2122 || r == 0x2139 || r == 0x3030 || r == 0x303D || r == 0x3297 || r == 0x3299:
		return true
	}
	return false
}

// EmojiUIFonts returns the color emoji font files in the set's font
// directories as UIFonts (face index 0), in search order, for hosts that
// build their own font collection, such as the viewer's UI shaper.
// Unlike Emoji, the candidates are not checked against the page
// renderer's sbix/COLR reader: the host's own font machinery accepts
// more color formats (for example CBDT), and it skips files it cannot
// parse, so every candidate is returned and the host tries them in
// order.
func (s *FontSet) EmojiUIFonts() []UIFont {
	dirs := s.dirs
	if len(dirs) == 0 {
		dirs = DefaultFontDirs()
	}
	var fonts []UIFont
	for _, p := range emojiFontCandidates(dirs) {
		fonts = append(fonts, UIFont{Path: p, Index: 0})
	}
	return fonts
}

// Emoji returns the color emoji font in the set's font directories, or nil.
func (s *FontSet) Emoji() *EmojiFont {
	s.emojiOnce.Do(func() {
		dirs := s.dirs
		if len(dirs) == 0 {
			dirs = DefaultFontDirs()
		}
		s.emoji = findEmojiFont(dirs)
	})
	return s.emoji
}

// EmojiFor returns the bitmap emoji that stands in for r when face has no
// glyph for it; nil when face draws r itself or no emoji font has it.
func (s *FontSet) EmojiFor(face *Face, r rune) *EmojiFont {
	if !isEmojiRune(r) || (face != nil && face.GlyphID(r) != 0) {
		return nil
	}
	if e := s.Emoji(); e.Glyph(r) != nil {
		return e
	}
	return nil
}

// IsEmojiJoiner reports whether r is a variation selector or the zero width
// joiner. Emoji sequences are not composed, so these are drawn as nothing and
// take no width.
func IsEmojiJoiner(r rune) bool { return r == 0xFE0F || r == 0xFE0E || r == 0x200D }
