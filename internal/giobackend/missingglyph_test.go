package giobackend

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/text"
)

// dejavuOnlyFontSet loads a FontSet from a directory holding only
// DejaVu Sans (regular and bold), a Latin-only font with no Japanese
// glyphs, mirroring the environment reported in Issue #434.
func dejavuOnlyFontSet(t *testing.T) *text.FontSet {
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
	if fonts.Regular.GlyphID('あ') != 0 {
		t.Fatal("DejaVu Sans unexpectedly has a glyph for 'あ'")
	}
	if fonts.Regular.GlyphID('A') == 0 {
		t.Fatal("DejaVu Sans has no glyph for 'A'")
	}
	return fonts
}

func TestRendererMissingGlyphsWithJapaneseText(t *testing.T) {
	r := NewRenderer()
	r.fonts = dejavuOnlyFontSet(t)
	p, err := ParseFile(writeHTML(t, `<html><body><p>こんにちは</p></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Session.Close()
	if _, err := r.Layout(p); err != nil {
		t.Fatal(err)
	}
	if !r.MissingGlyphs() {
		t.Error("MissingGlyphs = false, want true: Japanese text has no glyph in DejaVu Sans")
	}

	// The flag is sticky for the session: a later page without
	// missing glyphs does not clear it.
	p2, err := ParseFile(writeHTML(t, `<html><body><p>hello</p></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	defer p2.Session.Close()
	if _, err := r.Layout(p2); err != nil {
		t.Fatal(err)
	}
	if !r.MissingGlyphs() {
		t.Error("MissingGlyphs cleared by a later clean page, want it to stay true")
	}
}

func TestRendererMissingGlyphRunes(t *testing.T) {
	r := NewRenderer()
	r.fonts = dejavuOnlyFontSet(t)
	// Repeated characters are recorded once, in first-appearance order.
	p, err := ParseFile(writeHTML(t, `<html><body><p>ああい</p></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Session.Close()
	if _, err := r.Layout(p); err != nil {
		t.Fatal(err)
	}
	if got, want := r.MissingGlyphRunes(), []rune{'あ', 'い'}; !reflect.DeepEqual(got, want) {
		t.Errorf("MissingGlyphRunes = %q, want %q", string(got), string(want))
	}

	// A later page appends newly seen characters and keeps earlier ones.
	p2, err := ParseFile(writeHTML(t, `<html><body><p>うあ</p></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	defer p2.Session.Close()
	if _, err := r.Layout(p2); err != nil {
		t.Fatal(err)
	}
	if got, want := r.MissingGlyphRunes(), []rune{'あ', 'い', 'う'}; !reflect.DeepEqual(got, want) {
		t.Errorf("MissingGlyphRunes after 2nd page = %q, want %q", string(got), string(want))
	}

	// The returned slice is a copy: mutating it must not affect the Renderer.
	got := r.MissingGlyphRunes()
	got[0] = 'X'
	if r.MissingGlyphRunes()[0] != 'あ' {
		t.Error("MissingGlyphRunes returned the internal slice, want a copy")
	}
}

func TestRendererNoMissingGlyphsWithLatinText(t *testing.T) {
	r := NewRenderer()
	r.fonts = dejavuOnlyFontSet(t)
	p, err := ParseFile(writeHTML(t, `<html><body><p>hello world</p></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Session.Close()
	if _, err := r.Layout(p); err != nil {
		t.Fatal(err)
	}
	if r.MissingGlyphs() {
		t.Error("MissingGlyphs = true, want false: every character is covered by DejaVu Sans")
	}
	if got := r.MissingGlyphRunes(); len(got) != 0 {
		t.Errorf("MissingGlyphRunes = %q, want empty", string(got))
	}
}
