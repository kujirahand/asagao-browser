package giobackend

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/kujirahand/asagao-browser/internal/fontdefaults"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// defaultFallbackFontSet builds a Renderer font set over a directory holding
// the Go regular (base) and Go Mono faces. With withDefaults, a font-defaults
// table naming Go Mono as the language default is installed, as the browser
// does through SetFontDefaults.
func defaultFallbackFontSet(t *testing.T, withDefaults bool) *text.FontSet {
	t.Helper()
	dir := t.TempDir()
	regular := filepath.Join(dir, "regular.ttf")
	for path, data := range map[string][]byte{
		regular:                        goregular.TTF,
		filepath.Join(dir, "mono.ttf"): gomono.TTF,
	} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	r := NewRenderer()
	r.loadFontSet = func([]string, string, string, string, string) (*text.FontSet, error) {
		return text.LoadFontSet([]string{dir}, regular, "", "", "")
	}
	if withDefaults {
		table, err := fontdefaults.Parse([]byte(`{
  "version": 1,
  "profiles": {"*": {"*": {"default": ["Go Mono"]}}}
}`))
		if err != nil {
			t.Fatal(err)
		}
		r.SetFontDefaults(table, "", false)
	}
	fs, err := r.fontSet()
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

// Issue #691: with font defaults installed (the browser), an unresolvable
// family list falls back to the language default face; without them (the
// CLI), it keeps falling back to the base face.
func TestFontSetDefaultFallbackWiring(t *testing.T) {
	fs := defaultFallbackFontSet(t, true)
	def := fs.FaceFor([]string{"Go Mono"}, false, false)
	if def == nil || def == fs.BaseFace(false, false) {
		t.Fatalf("default face not distinct: %p", def)
	}
	if got := fs.FaceFor([]string{"No Such Family XYZ"}, false, false); got != def {
		t.Errorf("with defaults: got %p, want the default face %p", got, def)
	}

	plain := defaultFallbackFontSet(t, false)
	if got := plain.FaceFor([]string{"No Such Family XYZ"}, false, false); got != plain.BaseFace(false, false) {
		t.Errorf("without defaults: got %p, want the base face %p", got, plain.BaseFace(false, false))
	}
}
