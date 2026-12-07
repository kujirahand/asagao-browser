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
