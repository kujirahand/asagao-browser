package text

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/gofont/gosmallcaps"
)

func newDefaultFallbackSet(t *testing.T, generic map[string]string, fallback bool) *FontSet {
	t.Helper()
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
	fs.SetGenericFamilies(generic)
	if fallback {
		fs.SetDefaultFallback(true)
	}
	return fs
}

func TestDefaultFallback(t *testing.T) {
	const missing = "No Such Family XYZ"
	defGeneric := map[string]string{"default": "Go Mono"}

	t.Run("enabled uses default before base", func(t *testing.T) {
		fs := newDefaultFallbackSet(t, defGeneric, true)
		want := fs.faceForGenericName("default", false)
		got := fs.FaceFor([]string{missing}, false, false)
		if want == nil || want == fs.Regular {
			t.Fatalf("test default face is not distinct: default=%p base=%p", want, fs.Regular)
		}
		if got != want {
			t.Errorf("got %p, want default face %p (base %p)", got, want, fs.Regular)
		}
	})

	t.Run("disabled keeps base face", func(t *testing.T) {
		fs := newDefaultFallbackSet(t, defGeneric, false)
		if got := fs.FaceFor([]string{missing}, false, false); got != fs.Regular {
			t.Errorf("got %p, want base face %p", got, fs.Regular)
		}
	})

	t.Run("unresolvable default keeps base face", func(t *testing.T) {
		fs := newDefaultFallbackSet(t, map[string]string{"default": "No Such Default"}, true)
		if got := fs.FaceFor([]string{missing}, false, false); got != fs.Regular {
			t.Errorf("got %p, want base face %p", got, fs.Regular)
		}
	})

	t.Run("installed family wins over default", func(t *testing.T) {
		fs := newDefaultFallbackSet(t, defGeneric, true)
		def := fs.faceForGenericName("default", false)
		got := fs.FaceFor([]string{"Go Smallcaps"}, false, false)
		if got == nil || got == def || got == fs.Regular {
			t.Errorf("got %p, want the Go Smallcaps face (default %p, base %p)", got, def, fs.Regular)
		}
	})
}
