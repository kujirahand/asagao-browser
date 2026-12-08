package text

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/gofont/gosmallcaps"
)

func TestFallbackForChain(t *testing.T) {
	dir := t.TempDir()
	regular := filepath.Join(dir, "regular.ttf")
	for path, data := range map[string][]byte{
		regular:                             goregular.TTF,
		filepath.Join(dir, "mono.ttf"):      gomono.TTF,
		filepath.Join(dir, "smallcaps.ttf"): gosmallcaps.TTF,
	} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	fs, err := LoadFontSet([]string{dir}, regular, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	// Configure the generic families directly, as SetGenericFamilies would.
	fs.generic = map[string]string{"default": "Go Mono", "sans-serif": "Go Smallcaps"}
	def := fs.faceForGenericName("default", false)
	sans := fs.faceForGenericName("sans-serif", false)
	if def == nil || sans == nil || def == sans || def == fs.Regular || sans == fs.Regular {
		t.Fatalf("test faces not distinct: base=%p default=%p sans-serif=%p", fs.Regular, def, sans)
	}

	// Control glyph coverage through the per-face glyph cache.
	const r = 'あ'
	has := func(f *Face, ok bool) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if ok {
			f.gid[r] = 1
		} else {
			f.gid[r] = 0
		}
	}
	other := &Face{gid: map[rune]uint16{r: 0}}

	has(fs.Regular, true)
	has(def, true)
	has(sans, true)
	if got := fs.FallbackFor(fs.Regular, r, false); got != nil {
		t.Errorf("face has the glyph: got %p, want nil", got)
	}

	has(def, true)
	has(sans, true)
	if got := fs.FallbackFor(other, r, false); got != fs.Regular {
		t.Errorf("base has the glyph: got %p, want base", got)
	}

	has(fs.Regular, false)
	if got := fs.FallbackFor(other, r, false); got != def {
		t.Errorf("base lacks the glyph: got %p, want default %p", got, def)
	}

	has(def, false)
	if got := fs.FallbackFor(other, r, false); got != sans {
		t.Errorf("base and default lack the glyph: got %p, want sans-serif %p", got, sans)
	}

	has(sans, false)
	if got := fs.FallbackFor(other, r, false); got != nil {
		t.Errorf("no candidate has the glyph: got %p, want nil", got)
	}

	// Unconfigured generics are skipped (CLI/library use).
	has(fs.Regular, false)
	has(def, true)
	fs.generic = nil
	if got := fs.FallbackFor(other, r, false); got != nil {
		t.Errorf("unconfigured generics: got %p, want nil", got)
	}
}
