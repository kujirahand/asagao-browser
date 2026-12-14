package layout

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/text"
)

// dejavuOnlyFonts loads a FontSet from a directory holding only
// DejaVu Sans, which has Latin glyphs but no Japanese glyphs.
func dejavuOnlyFonts(t *testing.T) *text.FontSet {
	t.Helper()
	const srcDir = "/usr/share/fonts/truetype/dejavu"
	dir := t.TempDir()
	for _, name := range []string{"DejaVuSans.ttf", "DejaVuSans-Bold.ttf"} {
		data, err := os.ReadFile(filepath.Join(srcDir, name))
		if err != nil {
			t.Skipf("%s not available: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fonts, err := text.LoadFontSet([]string{dir}, "", "", "", "")
	if err != nil {
		t.Fatalf("LoadFontSet: %v", err)
	}
	return fonts
}

func TestMissingGlyphRunesDistinctInOrder(t *testing.T) {
	fonts := dejavuOnlyFonts(t)
	pages := []*Page{{Items: []Item{
		TextItem{Text: "ああい あ"},
		TextItem{Text: "うい"},
	}}}
	got := MissingGlyphRunes(pages, fonts)
	want := []rune{'あ', 'い', 'う'}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("MissingGlyphRunes = %q, want %q", string(got), string(want))
	}
}

// dejavuEmojiFonts loads a FontSet whose regular face is DejaVu Sans
// (pinned via regularFile, so it cannot draw pictographs) with Noto
// Color Emoji also present in the same directory, so FontSet.Emoji
// finds a color emoji font.
func dejavuEmojiFonts(t *testing.T) *text.FontSet {
	t.Helper()
	dir := t.TempDir()
	copyFont := func(srcDir, name string) string {
		data, err := os.ReadFile(filepath.Join(srcDir, name))
		if err != nil {
			t.Skipf("%s not available: %v", name, err)
		}
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	regular := copyFont("/usr/share/fonts/truetype/dejavu", "DejaVuSans.ttf")
	copyFont("/usr/share/fonts/truetype/noto", "NotoColorEmoji.ttf")
	fonts, err := text.LoadFontSet([]string{dir}, regular, "", "", "")
	if err != nil {
		t.Fatalf("LoadFontSet: %v", err)
	}
	if fonts.Emoji() == nil {
		t.Skip("no supported color emoji font found in the test directory")
	}
	return fonts
}

// Emoji the text face cannot draw are not missing glyphs when the
// color emoji font stands in for them, as the drawing paths do
// (Issue #821). A character no font can draw is still reported.
func TestMissingGlyphRunesEmojiCoveredByEmojiFont(t *testing.T) {
	fonts := dejavuEmojiFonts(t)
	for _, r := range []rune{'🔍', '⭐'} {
		if fonts.Regular.GlyphID(r) != 0 {
			t.Skipf("regular face unexpectedly has a glyph for %U", r)
		}
		if fonts.EmojiFor(fonts.Regular, r) == nil {
			t.Skipf("emoji font has no glyph for %U", r)
		}
	}
	pages := []*Page{{Items: []Item{
		TextItem{Text: "🔍⭐"},
		TextItem{Text: "あ"},
	}}}
	got := MissingGlyphRunes(pages, fonts)
	want := []rune{'あ'}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("MissingGlyphRunes = %q, want %q", string(got), string(want))
	}
}

func TestMissingGlyphRunesNoneForLatin(t *testing.T) {
	fonts := dejavuOnlyFonts(t)
	pages := []*Page{{Items: []Item{TextItem{Text: "hello world"}}}}
	if got := MissingGlyphRunes(pages, fonts); len(got) != 0 {
		t.Errorf("MissingGlyphRunes = %q, want empty", string(got))
	}
	if got := MissingGlyphRunes(nil, fonts); len(got) != 0 {
		t.Errorf("MissingGlyphRunes(nil) = %q, want empty", string(got))
	}
	if got := MissingGlyphRunes(pages, nil); len(got) != 0 {
		t.Errorf("MissingGlyphRunes(nil fonts) = %q, want empty", string(got))
	}
}
