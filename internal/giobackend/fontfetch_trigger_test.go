package giobackend

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/kujirahand/asagao-browser/internal/fontdefaults"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// goFontDir writes the embedded Go Regular font into a temp dir and returns
// the dir and the family name.
func goFontDir(t *testing.T) (string, string) {
	t.Helper()
	face, err := text.ParseFace(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "goregular.ttf"), goregular.TTF, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, face.FamilyName()
}

// goFontRenderer returns a Renderer whose "system" fonts are the Go font in dir.
func goFontRenderer(dir string) *Renderer {
	r := NewRenderer()
	r.loadFontSet = func([]string, string, string, string, string) (*text.FontSet, error) {
		return text.LoadFontSet([]string{dir}, "", "", "", "")
	}
	return r
}

func parseTable(t *testing.T, src string) *fontdefaults.Table {
	t.Helper()
	table, err := fontdefaults.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return table
}

func TestSetExtraFontDirsSearchedLast(t *testing.T) {
	r := NewRenderer()
	var got []string
	r.loadFontSet = func(paths []string, _, _, _, _ string) (*text.FontSet, error) {
		got = paths
		return nil, errors.New("stop")
	}
	extra := []string{filepath.Join("a", "one"), filepath.Join("a", "two")}
	r.SetExtraFontDirs(extra)
	_, _ = r.fontSet()
	if len(got) < len(extra) {
		t.Fatalf("paths = %v", got)
	}
	tail := got[len(got)-len(extra):]
	for i := range extra {
		if tail[i] != extra[i] {
			t.Fatalf("extra dirs must come last in order: paths = %v", got)
		}
	}

	// Setting the dirs drops a cached font set.
	dir, _ := goFontDir(t)
	r2 := goFontRenderer(dir)
	if _, err := r2.fontSet(); err != nil {
		t.Fatal(err)
	}
	r2.SetExtraFontDirs(extra)
	if r2.fonts != nil {
		t.Error("SetExtraFontDirs must reset the cached font set")
	}
}

func TestSetExtraFontDirsRealFont(t *testing.T) {
	dir, family := goFontDir(t)
	r := NewRenderer()
	r.loadFontSet = func(paths []string, a, b, c, d string) (*text.FontSet, error) {
		// Search only the extra dir (the last path) so the test does not
		// depend on the machine's fonts.
		return text.LoadFontSet(paths[len(paths)-1:], a, b, c, d)
	}
	r.SetExtraFontDirs([]string{dir})
	fonts, err := r.fontSet()
	if err != nil {
		t.Fatal(err)
	}
	if !fonts.HasFamily(family) {
		t.Errorf("family %q from the extra dir was not found", family)
	}
}

func TestNeedsFallbackFonts(t *testing.T) {
	dir, family := goFontDir(t)

	t.Run("load failure with fallback", func(t *testing.T) {
		r := noFontsRenderer()
		face, err := text.ParseFace(goregular.TTF)
		if err != nil {
			t.Fatal(err)
		}
		r.SetFontFallback(func(dirs []string) (*text.FontSet, error) {
			return text.NewFontSet(dirs, face, nil), nil
		})
		if !r.NeedsFallbackFonts() {
			t.Error("a load failure covered by the embedded fallback must qualify")
		}
	})

	t.Run("load failure without fallback", func(t *testing.T) {
		if noFontsRenderer().NeedsFallbackFonts() {
			t.Error("a hard load error has no usable window; must not qualify")
		}
	})

	t.Run("no table, load ok", func(t *testing.T) {
		if goFontRenderer(dir).NeedsFallbackFonts() {
			t.Error("without a table only the load failure counts")
		}
	})

	t.Run("os+lang", func(t *testing.T) {
		table := parseTable(t, `{
  "version": 1,
  "profiles": {
    "`+runtime.GOOS+`": {"ja": {"sans-serif": ["`+family+`"], "default": ["`+family+`"]}},
    "*": {"*": {"default": ["No Such Font"]}}
  }
}`)
		r := goFontRenderer(dir)
		r.SetFontDefaults(table, "ja", true)
		if r.NeedsFallbackFonts() {
			t.Error("sans-serif resolved at os+lang must not qualify")
		}
	})

	t.Run("unassigned", func(t *testing.T) {
		table := parseTable(t, `{
  "version": 1,
  "profiles": {"*": {"*": {"sans-serif": ["No Such Font"], "default": ["No Such Font"]}}}
}`)
		r := goFontRenderer(dir)
		r.SetFontDefaults(table, "ja", true)
		if !r.NeedsFallbackFonts() {
			t.Error("sans-serif without an installed candidate must qualify")
		}
	})

	t.Run("fallback stage", func(t *testing.T) {
		table := parseTable(t, `{
  "version": 1,
  "profiles": {"*": {"*": {"sans-serif": ["No Such Font"], "default": ["No Such Font"]}}},
  "fallbackFonts": {"*": ["pkg"]},
  "packages": {"pkg": {"families": {"sans-serif": "`+family+`", "default": "`+family+`"}}}
}`)
		r := goFontRenderer(dir)
		r.SetFontDefaults(table, "ja", true)
		if !r.NeedsFallbackFonts() {
			t.Error("sans-serif resolved at the fallback stage must qualify")
		}
	})
}
