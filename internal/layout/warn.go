package layout

import (
	"fmt"
	"unicode"

	"github.com/kujirahand/asagao-browser/internal/text"
	"github.com/kujirahand/asagao-browser/internal/warn"
)

// eachMissingGlyph calls fn for every rune occurrence in the final
// drawing items that the resolved face has no glyph for, using the
// same face selection and skip rules as WarnMissingGlyphs.
func eachMissingGlyph(pages []*Page, fonts *text.FontSet, fn func(r rune)) {
	if fonts == nil {
		return
	}
	type key struct {
		face *text.Face
		r    rune
	}
	cache := map[key]bool{}
	for _, p := range pages {
		if p == nil {
			continue
		}
		for _, item := range p.Items {
			t, ok := item.(TextItem)
			if !ok {
				continue
			}
			face := t.Face
			if face == nil {
				face = fonts.Regular
				if t.Bold {
					face = fonts.Bold
				}
			}
			if face == nil {
				continue
			}
			for _, r := range t.Text {
				if unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
					continue
				}
				k := key{face, r}
				missing, ok := cache[k]
				if !ok {
					missing = face.GlyphID(r) == 0
					if missing && fonts.EmojiFor(face, r) != nil {
						// The drawing paths (giobackend, raster) stand
						// in the color emoji bitmap for a rune the text
						// face cannot draw, so it is not shown as tofu
						// (Issue #821).
						missing = false
					}
					cache[k] = missing
				}
				if missing {
					fn(r)
				}
			}
		}
	}
}

// WarnMissingGlyphs checks only final drawing items, not repeated layout measurements.
func WarnMissingGlyphs(pages []*Page, fonts *text.FontSet, w *warn.Collector) {
	if w == nil {
		return
	}
	eachMissingGlyph(pages, fonts, func(r rune) {
		id := fmt.Sprintf("U+%04X", r)
		w.Add("missing-glyph", id, fmt.Sprintf("missing glyph: %s (%c)", id, r))
	})
}

// MissingGlyphRunes returns the distinct runes that the fonts have
// no glyph for (shown as tofu), in first-appearance order.
func MissingGlyphRunes(pages []*Page, fonts *text.FontSet) []rune {
	var out []rune
	seen := map[rune]bool{}
	eachMissingGlyph(pages, fonts, func(r rune) {
		if seen[r] {
			return
		}
		seen[r] = true
		out = append(out, r)
	})
	return out
}
